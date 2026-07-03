import { computed, onMounted, reactive, ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { api, messageOf } from '../api';
import { useI18n } from 'vue-i18n';
const props = defineProps();
const emit = defineEmits();
const { t } = useI18n();
const form = reactive({ mode: 'create', port: 80, root: '/var/www/app', proxies: [{ path: '/api/', target: 'http://127.0.0.1:3000' }] });
const files = ref([]);
const folderFiles = ref([]);
const folderInput = ref();
const subFilesOnly = ref(true);
const fileProgress = ref([]);
const busy = ref(false);
const services = ref([]);
const selectedService = ref('');
const previewSelection = ref('');
const previewService = computed(() => services.value.find(service => serviceKey(service) === previewSelection.value));
const progressVisible = ref(false);
const uploadPercent = ref(0);
const remotePercent = ref(0);
const stageStatus = reactive({});
const stageMessage = reactive({});
const uploadKind = ref('files');
const progressStages = computed(() => uploadKind.value === 'zip'
    ? ['upload', 'remote_upload', 'unzip', 'build', 'publish']
    : ['upload', 'remote_upload', 'publish']);
const scanLoading = ref(false);
function addProxy() { form.proxies.push({ path: '/', target: '' }); }
function removeProxy(index) { form.proxies.splice(index, 1); }
async function submit() {
    const selectedFiles = folderFiles.value.length ? folderFiles.value : files.value.flatMap(file => file.raw ? [file.raw] : []);
    if (!selectedFiles.length) {
        ElMessage.warning(t('deploy.chooseFile'));
        return;
    }
    busy.value = true;
    try {
        if (form.mode === 'create') {
            const { data } = await api.post(`/servers/${props.server.id}/deploy/validate`, form);
            if (data.portInUse)
                throw new Error(t('deploy.duplicatePort'));
            if (data.pathState === 'nonempty')
                await ElMessageBox.confirm(t('deploy.existingFiles'), t('deploy.existingTitle'), { type: 'warning' });
            else if (data.pathState === 'file')
                throw new Error(t('deploy.rootFile'));
        }
        const body = new FormData();
        body.append('mode', form.mode);
        body.append('port', String(form.port));
        body.append('root', form.root);
        if (form.mode === 'replace') {
            const service = services.value.find(item => serviceKey(item) === selectedService.value);
            if (!service)
                throw new Error(t('deploy.selectExistingRequired'));
            body.append('serviceFile', service.file);
            body.append('serviceIndex', String(service.index));
        }
        form.proxies.forEach(rule => { body.append('proxyPath', rule.path); body.append('proxyTarget', rule.target); });
        uploadKind.value = folderFiles.value.length ? 'folder' : (selectedFiles.some(file => file.name.toLowerCase().endsWith('.zip')) ? 'zip' : 'files');
        progressVisible.value = true;
        uploadPercent.value = 0;
        Object.keys(stageStatus).forEach(key => delete stageStatus[key]);
        Object.keys(stageMessage).forEach(key => delete stageMessage[key]);
        progressStages.value.forEach(stage => stageStatus[stage] = 'wait');
        stageStatus.upload = 'process';
        fileProgress.value = selectedFiles.map(file => ({ path: artifactPath(file), size: file.size, percent: 0, remotePercent: 0, status: 'wait' }));
        remotePercent.value = 0;
        if (folderFiles.value.length) {
            const { data } = await api.post(`/servers/${props.server.id}/deploy/uploads`);
            const uploadId = data.uploadId;
            const totalBytes = Math.max(1, selectedFiles.reduce((sum, file) => sum + file.size, 0));
            let completedBytes = 0;
            for (let index = 0; index < selectedFiles.length; index++) {
                const file = selectedFiles[index];
                const item = fileProgress.value[index];
                item.status = 'uploading';
                const fileBody = new FormData();
                fileBody.append('path', item.path);
                fileBody.append('file', file);
                try {
                    await uploadStagedFileXHR(props.server.id, uploadId, fileBody, loadedBytes => {
                        const loaded = Math.min(file.size, loadedBytes);
                        item.percent = file.size ? Math.round(loaded * 100 / file.size) : 100;
                        uploadPercent.value = Math.round((completedBytes + loaded) * 100 / totalBytes);
                    });
                    completedBytes += file.size;
                    item.percent = 100;
                    item.status = 'success';
                }
                catch (error) {
                    item.status = 'error';
                    stageStatus.upload = 'error';
                    throw error;
                }
            }
            uploadPercent.value = 100;
            stageStatus.upload = 'success';
            body.append('uploadId', uploadId);
        }
        else {
            selectedFiles.forEach(file => {
                body.append('files', file);
                body.append('paths', file.name);
            });
        }
        let consumed = 0;
        let streamError = '';
        const consume = (text, final = false) => {
            const available = text.slice(consumed);
            const lines = available.split('\n');
            if (!final)
                lines.pop();
            consumed += lines.reduce((total, line) => total + line.length + 1, 0);
            for (const line of lines) {
                if (!line.trim())
                    continue;
                const event = JSON.parse(line);
                if (event.stage === 'remote_file' && event.path) {
                    const item = fileProgress.value.find(file => file.path === event.path);
                    if (item && event.loaded !== undefined && event.total !== undefined) {
                        item.remotePercent = event.total ? Math.min(100, Math.round(event.loaded * 100 / event.total)) : 100;
                        const total = Math.max(1, fileProgress.value.reduce((sum, file) => sum + file.size, 0));
                        const remotelyLoaded = fileProgress.value.reduce((sum, file) => sum + file.size * file.remotePercent / 100, 0);
                        remotePercent.value = Math.min(100, Math.round(remotelyLoaded * 100 / total));
                    }
                    continue;
                }
                stageStatus[event.stage] = event.status === 'running' ? 'process' : event.status === 'done' ? 'success' : 'error';
                stageMessage[event.stage] = event.message || '';
                if (event.status === 'error')
                    streamError = event.message || t('deploy.transferFailed');
            }
        };
        const response = await api.post(`/servers/${props.server.id}/deploy`, body, {
            timeout: 30 * 60_000,
            responseType: 'text',
            transformResponse: [(value) => value],
            onUploadProgress: event => {
                if (folderFiles.value.length)
                    return;
                uploadPercent.value = event.total ? Math.round(event.loaded * 100 / event.total) : 0;
                if (uploadPercent.value >= 100)
                    stageStatus.upload = 'success';
            },
            onDownloadProgress: event => {
                const xhr = event.event?.currentTarget;
                if (xhr?.responseText)
                    consume(xhr.responseText);
            },
        });
        consume(String(response.data || ''), true);
        if (streamError)
            throw new Error(streamError);
        ElMessage.success(t('deploy.complete'));
        emit('deployed');
    }
    catch (e) {
        ElMessage.error(messageOf(e));
    }
    finally {
        busy.value = false;
    }
}
function selectFolder(event) {
    const input = event.target;
    folderFiles.value = Array.from(input.files || []);
    if (folderFiles.value.length)
        files.value = [];
}
function selectRegularFiles() {
    folderFiles.value = [];
    if (folderInput.value)
        folderInput.value.value = '';
}
function artifactPath(file) {
    if (!folderFiles.value.length)
        return file.name;
    const relative = file.webkitRelativePath || file.name;
    if (!subFilesOnly.value)
        return relative;
    const parts = relative.split('/');
    return parts.length > 1 ? parts.slice(1).join('/') : parts[0];
}
function uploadStagedFileXHR(serverId, uploadId, body, onProgress) {
    return new Promise((resolve, reject) => {
        const xhr = new XMLHttpRequest();
        xhr.open('POST', `/api/servers/${serverId}/deploy/uploads/${uploadId}/files`);
        const token = sessionStorage.getItem('adminToken');
        if (token)
            xhr.setRequestHeader('X-Admin-Token', token);
        xhr.upload.onprogress = event => onProgress(event.loaded);
        xhr.onerror = () => reject(new Error(t('deploy.transferFailed')));
        xhr.onload = () => {
            if (xhr.status >= 200 && xhr.status < 300)
                resolve();
            else {
                try {
                    reject(new Error(JSON.parse(xhr.responseText).error || t('deploy.transferFailed')));
                }
                catch {
                    reject(new Error(t('deploy.transferFailed')));
                }
            }
        };
        xhr.send(body);
    });
}
const formatLocalProgress = (value) => `${t('deploy.localShort')} ${value}%`;
const formatRemoteProgress = (value) => `${t('deploy.remoteShort')} ${value}%`;
async function scanLatest() {
    scanLoading.value = true;
    try {
        const blocks = (await api.get(`/servers/${props.server.id}/nginx`)).data;
        services.value = blocks.filter(block => !!block.rootPath);
        if (services.value.length)
            previewSelection.value = serviceKey(services.value.at(-1));
    }
    catch (error) {
        ElMessage.error(messageOf(error));
    }
    finally {
        scanLoading.value = false;
    }
}
function serviceKey(service) { return `${service.file}::${service.index}`; }
function chooseService(value) {
    const service = services.value.find(item => serviceKey(item) === value);
    if (service) {
        form.port = service.listenPort;
        form.root = service.rootPath;
    }
}
onMounted(scanLatest);
debugger; /* PartiallyEnd: #3632/scriptSetup.vue */
const __VLS_ctx = {};
let __VLS_components;
let __VLS_directives;
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
    ...{ class: "narrow" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "page-title" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h1, __VLS_intrinsicElements.h1)({});
(__VLS_ctx.$t('deploy.title'));
__VLS_asFunctionalElement(__VLS_intrinsicElements.p, __VLS_intrinsicElements.p)({});
(__VLS_ctx.$t('deploy.subtitle'));
if (__VLS_ctx.form.mode === 'create') {
    const __VLS_0 = {}.ElCard;
    /** @type {[typeof __VLS_components.ElCard, typeof __VLS_components.elCard, typeof __VLS_components.ElCard, typeof __VLS_components.elCard, ]} */ ;
    // @ts-ignore
    const __VLS_1 = __VLS_asFunctionalComponent(__VLS_0, new __VLS_0({
        ...{ class: "service-preview" },
        shadow: "never",
    }));
    const __VLS_2 = __VLS_1({
        ...{ class: "service-preview" },
        shadow: "never",
    }, ...__VLS_functionalComponentArgsRest(__VLS_1));
    __VLS_asFunctionalDirective(__VLS_directives.vLoading)(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.scanLoading) }, null, null);
    __VLS_3.slots.default;
    {
        const { header: __VLS_thisSlot } = __VLS_3.slots;
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
        __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
        (__VLS_ctx.$t('deploy.preview'));
        __VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
        (__VLS_ctx.$t('deploy.previewHint'));
    }
    if (__VLS_ctx.services.length) {
        const __VLS_4 = {}.ElSelect;
        /** @type {[typeof __VLS_components.ElSelect, typeof __VLS_components.elSelect, typeof __VLS_components.ElSelect, typeof __VLS_components.elSelect, ]} */ ;
        // @ts-ignore
        const __VLS_5 = __VLS_asFunctionalComponent(__VLS_4, new __VLS_4({
            modelValue: (__VLS_ctx.previewSelection),
            filterable: true,
            placeholder: (__VLS_ctx.$t('deploy.selectReference')),
            ...{ style: {} },
        }));
        const __VLS_6 = __VLS_5({
            modelValue: (__VLS_ctx.previewSelection),
            filterable: true,
            placeholder: (__VLS_ctx.$t('deploy.selectReference')),
            ...{ style: {} },
        }, ...__VLS_functionalComponentArgsRest(__VLS_5));
        __VLS_7.slots.default;
        for (const [service] of __VLS_getVForSourceType((__VLS_ctx.services))) {
            const __VLS_8 = {}.ElOption;
            /** @type {[typeof __VLS_components.ElOption, typeof __VLS_components.elOption, ]} */ ;
            // @ts-ignore
            const __VLS_9 = __VLS_asFunctionalComponent(__VLS_8, new __VLS_8({
                key: (__VLS_ctx.serviceKey(service)),
                value: (__VLS_ctx.serviceKey(service)),
                label: (`:${service.listenPort} — ${service.rootPath}`),
            }));
            const __VLS_10 = __VLS_9({
                key: (__VLS_ctx.serviceKey(service)),
                value: (__VLS_ctx.serviceKey(service)),
                label: (`:${service.listenPort} — ${service.rootPath}`),
            }, ...__VLS_functionalComponentArgsRest(__VLS_9));
        }
        var __VLS_7;
        if (__VLS_ctx.previewService) {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
                ...{ class: "preview-grid" },
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
            __VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
            (__VLS_ctx.$t('nginx.port'));
            __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
            (__VLS_ctx.previewService.listenPort);
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
            __VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
            (__VLS_ctx.$t('nginx.root'));
            __VLS_asFunctionalElement(__VLS_intrinsicElements.code, __VLS_intrinsicElements.code)({});
            (__VLS_ctx.previewService.rootPath || '—');
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
            __VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
            (__VLS_ctx.$t('nginx.proxy'));
            const __VLS_12 = {}.ElTag;
            /** @type {[typeof __VLS_components.ElTag, typeof __VLS_components.elTag, typeof __VLS_components.ElTag, typeof __VLS_components.elTag, ]} */ ;
            // @ts-ignore
            const __VLS_13 = __VLS_asFunctionalComponent(__VLS_12, new __VLS_12({
                type: (__VLS_ctx.previewService.hasProxy ? 'success' : 'info'),
            }));
            const __VLS_14 = __VLS_13({
                type: (__VLS_ctx.previewService.hasProxy ? 'success' : 'info'),
            }, ...__VLS_functionalComponentArgsRest(__VLS_13));
            __VLS_15.slots.default;
            (__VLS_ctx.previewService.hasProxy ? __VLS_ctx.$t('deploy.proxyOn') : __VLS_ctx.$t('deploy.proxyOff'));
            var __VLS_15;
        }
    }
    else {
        const __VLS_16 = {}.ElEmpty;
        /** @type {[typeof __VLS_components.ElEmpty, typeof __VLS_components.elEmpty, ]} */ ;
        // @ts-ignore
        const __VLS_17 = __VLS_asFunctionalComponent(__VLS_16, new __VLS_16({
            description: (__VLS_ctx.$t('deploy.noPreview')),
            imageSize: (44),
        }));
        const __VLS_18 = __VLS_17({
            description: (__VLS_ctx.$t('deploy.noPreview')),
            imageSize: (44),
        }, ...__VLS_functionalComponentArgsRest(__VLS_17));
    }
    var __VLS_3;
}
const __VLS_20 = {}.ElCard;
/** @type {[typeof __VLS_components.ElCard, typeof __VLS_components.elCard, typeof __VLS_components.ElCard, typeof __VLS_components.elCard, ]} */ ;
// @ts-ignore
const __VLS_21 = __VLS_asFunctionalComponent(__VLS_20, new __VLS_20({
    shadow: "never",
}));
const __VLS_22 = __VLS_21({
    shadow: "never",
}, ...__VLS_functionalComponentArgsRest(__VLS_21));
__VLS_23.slots.default;
const __VLS_24 = {}.ElForm;
/** @type {[typeof __VLS_components.ElForm, typeof __VLS_components.elForm, typeof __VLS_components.ElForm, typeof __VLS_components.elForm, ]} */ ;
// @ts-ignore
const __VLS_25 = __VLS_asFunctionalComponent(__VLS_24, new __VLS_24({
    labelPosition: "top",
}));
const __VLS_26 = __VLS_25({
    labelPosition: "top",
}, ...__VLS_functionalComponentArgsRest(__VLS_25));
__VLS_27.slots.default;
const __VLS_28 = {}.ElFormItem;
/** @type {[typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, ]} */ ;
// @ts-ignore
const __VLS_29 = __VLS_asFunctionalComponent(__VLS_28, new __VLS_28({
    label: (__VLS_ctx.$t('deploy.operation')),
}));
const __VLS_30 = __VLS_29({
    label: (__VLS_ctx.$t('deploy.operation')),
}, ...__VLS_functionalComponentArgsRest(__VLS_29));
__VLS_31.slots.default;
const __VLS_32 = {}.ElSegmented;
/** @type {[typeof __VLS_components.ElSegmented, typeof __VLS_components.elSegmented, ]} */ ;
// @ts-ignore
const __VLS_33 = __VLS_asFunctionalComponent(__VLS_32, new __VLS_32({
    modelValue: (__VLS_ctx.form.mode),
    options: ([{ label: __VLS_ctx.$t('deploy.create'), value: 'create' }, { label: __VLS_ctx.$t('deploy.replace'), value: 'replace' }]),
}));
const __VLS_34 = __VLS_33({
    modelValue: (__VLS_ctx.form.mode),
    options: ([{ label: __VLS_ctx.$t('deploy.create'), value: 'create' }, { label: __VLS_ctx.$t('deploy.replace'), value: 'replace' }]),
}, ...__VLS_functionalComponentArgsRest(__VLS_33));
var __VLS_31;
if (__VLS_ctx.form.mode === 'replace') {
    const __VLS_36 = {}.ElFormItem;
    /** @type {[typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, ]} */ ;
    // @ts-ignore
    const __VLS_37 = __VLS_asFunctionalComponent(__VLS_36, new __VLS_36({
        label: (__VLS_ctx.$t('deploy.existingService')),
        required: true,
    }));
    const __VLS_38 = __VLS_37({
        label: (__VLS_ctx.$t('deploy.existingService')),
        required: true,
    }, ...__VLS_functionalComponentArgsRest(__VLS_37));
    __VLS_39.slots.default;
    const __VLS_40 = {}.ElSelect;
    /** @type {[typeof __VLS_components.ElSelect, typeof __VLS_components.elSelect, typeof __VLS_components.ElSelect, typeof __VLS_components.elSelect, ]} */ ;
    // @ts-ignore
    const __VLS_41 = __VLS_asFunctionalComponent(__VLS_40, new __VLS_40({
        ...{ 'onChange': {} },
        modelValue: (__VLS_ctx.selectedService),
        filterable: true,
        placeholder: (__VLS_ctx.$t('deploy.selectExisting')),
        ...{ style: {} },
    }));
    const __VLS_42 = __VLS_41({
        ...{ 'onChange': {} },
        modelValue: (__VLS_ctx.selectedService),
        filterable: true,
        placeholder: (__VLS_ctx.$t('deploy.selectExisting')),
        ...{ style: {} },
    }, ...__VLS_functionalComponentArgsRest(__VLS_41));
    let __VLS_44;
    let __VLS_45;
    let __VLS_46;
    const __VLS_47 = {
        onChange: (__VLS_ctx.chooseService)
    };
    __VLS_43.slots.default;
    for (const [service] of __VLS_getVForSourceType((__VLS_ctx.services))) {
        const __VLS_48 = {}.ElOption;
        /** @type {[typeof __VLS_components.ElOption, typeof __VLS_components.elOption, typeof __VLS_components.ElOption, typeof __VLS_components.elOption, ]} */ ;
        // @ts-ignore
        const __VLS_49 = __VLS_asFunctionalComponent(__VLS_48, new __VLS_48({
            key: (__VLS_ctx.serviceKey(service)),
            value: (__VLS_ctx.serviceKey(service)),
            label: (`:${service.listenPort} — ${service.rootPath}`),
        }));
        const __VLS_50 = __VLS_49({
            key: (__VLS_ctx.serviceKey(service)),
            value: (__VLS_ctx.serviceKey(service)),
            label: (`:${service.listenPort} — ${service.rootPath}`),
        }, ...__VLS_functionalComponentArgsRest(__VLS_49));
        __VLS_51.slots.default;
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "service-option" },
        });
        __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
        (service.listenPort);
        __VLS_asFunctionalElement(__VLS_intrinsicElements.code, __VLS_intrinsicElements.code)({});
        (service.rootPath);
        var __VLS_51;
    }
    var __VLS_43;
    var __VLS_39;
}
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "form-row" },
});
const __VLS_52 = {}.ElFormItem;
/** @type {[typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, ]} */ ;
// @ts-ignore
const __VLS_53 = __VLS_asFunctionalComponent(__VLS_52, new __VLS_52({
    label: (__VLS_ctx.$t('deploy.listenPort')),
}));
const __VLS_54 = __VLS_53({
    label: (__VLS_ctx.$t('deploy.listenPort')),
}, ...__VLS_functionalComponentArgsRest(__VLS_53));
__VLS_55.slots.default;
const __VLS_56 = {}.ElInputNumber;
/** @type {[typeof __VLS_components.ElInputNumber, typeof __VLS_components.elInputNumber, ]} */ ;
// @ts-ignore
const __VLS_57 = __VLS_asFunctionalComponent(__VLS_56, new __VLS_56({
    modelValue: (__VLS_ctx.form.port),
    disabled: (__VLS_ctx.form.mode === 'replace'),
    min: (1),
    max: (65535),
}));
const __VLS_58 = __VLS_57({
    modelValue: (__VLS_ctx.form.port),
    disabled: (__VLS_ctx.form.mode === 'replace'),
    min: (1),
    max: (65535),
}, ...__VLS_functionalComponentArgsRest(__VLS_57));
var __VLS_55;
const __VLS_60 = {}.ElFormItem;
/** @type {[typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, ]} */ ;
// @ts-ignore
const __VLS_61 = __VLS_asFunctionalComponent(__VLS_60, new __VLS_60({
    label: (__VLS_ctx.$t('deploy.root')),
}));
const __VLS_62 = __VLS_61({
    label: (__VLS_ctx.$t('deploy.root')),
}, ...__VLS_functionalComponentArgsRest(__VLS_61));
__VLS_63.slots.default;
const __VLS_64 = {}.ElInput;
/** @type {[typeof __VLS_components.ElInput, typeof __VLS_components.elInput, ]} */ ;
// @ts-ignore
const __VLS_65 = __VLS_asFunctionalComponent(__VLS_64, new __VLS_64({
    modelValue: (__VLS_ctx.form.root),
    disabled: (__VLS_ctx.form.mode === 'replace'),
    placeholder: "/var/www/app",
}));
const __VLS_66 = __VLS_65({
    modelValue: (__VLS_ctx.form.root),
    disabled: (__VLS_ctx.form.mode === 'replace'),
    placeholder: "/var/www/app",
}, ...__VLS_functionalComponentArgsRest(__VLS_65));
var __VLS_63;
if (__VLS_ctx.form.mode === 'create') {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "section-label" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({});
    (__VLS_ctx.$t('deploy.proxies'));
    const __VLS_68 = {}.ElButton;
    /** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
    // @ts-ignore
    const __VLS_69 = __VLS_asFunctionalComponent(__VLS_68, new __VLS_68({
        ...{ 'onClick': {} },
        text: true,
        type: "primary",
    }));
    const __VLS_70 = __VLS_69({
        ...{ 'onClick': {} },
        text: true,
        type: "primary",
    }, ...__VLS_functionalComponentArgsRest(__VLS_69));
    let __VLS_72;
    let __VLS_73;
    let __VLS_74;
    const __VLS_75 = {
        onClick: (__VLS_ctx.addProxy)
    };
    __VLS_71.slots.default;
    (__VLS_ctx.$t('deploy.addRule'));
    var __VLS_71;
    for (const [rule, index] of __VLS_getVForSourceType((__VLS_ctx.form.proxies))) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            key: (index),
            ...{ class: "proxy-row" },
        });
        const __VLS_76 = {}.ElInput;
        /** @type {[typeof __VLS_components.ElInput, typeof __VLS_components.elInput, ]} */ ;
        // @ts-ignore
        const __VLS_77 = __VLS_asFunctionalComponent(__VLS_76, new __VLS_76({
            modelValue: (rule.path),
            placeholder: "/api/",
        }));
        const __VLS_78 = __VLS_77({
            modelValue: (rule.path),
            placeholder: "/api/",
        }, ...__VLS_functionalComponentArgsRest(__VLS_77));
        const __VLS_80 = {}.ElInput;
        /** @type {[typeof __VLS_components.ElInput, typeof __VLS_components.elInput, ]} */ ;
        // @ts-ignore
        const __VLS_81 = __VLS_asFunctionalComponent(__VLS_80, new __VLS_80({
            modelValue: (rule.target),
            placeholder: "http://127.0.0.1:3000",
        }));
        const __VLS_82 = __VLS_81({
            modelValue: (rule.target),
            placeholder: "http://127.0.0.1:3000",
        }, ...__VLS_functionalComponentArgsRest(__VLS_81));
        const __VLS_84 = {}.ElButton;
        /** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
        // @ts-ignore
        const __VLS_85 = __VLS_asFunctionalComponent(__VLS_84, new __VLS_84({
            ...{ 'onClick': {} },
            text: true,
            type: "danger",
        }));
        const __VLS_86 = __VLS_85({
            ...{ 'onClick': {} },
            text: true,
            type: "danger",
        }, ...__VLS_functionalComponentArgsRest(__VLS_85));
        let __VLS_88;
        let __VLS_89;
        let __VLS_90;
        const __VLS_91 = {
            onClick: (...[$event]) => {
                if (!(__VLS_ctx.form.mode === 'create'))
                    return;
                __VLS_ctx.removeProxy(index);
            }
        };
        __VLS_87.slots.default;
        (__VLS_ctx.$t('common.remove'));
        var __VLS_87;
    }
}
const __VLS_92 = {}.ElFormItem;
/** @type {[typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, ]} */ ;
// @ts-ignore
const __VLS_93 = __VLS_asFunctionalComponent(__VLS_92, new __VLS_92({
    label: (__VLS_ctx.$t('deploy.artifacts')),
}));
const __VLS_94 = __VLS_93({
    label: (__VLS_ctx.$t('deploy.artifacts')),
}, ...__VLS_functionalComponentArgsRest(__VLS_93));
__VLS_95.slots.default;
const __VLS_96 = {}.ElUpload;
/** @type {[typeof __VLS_components.ElUpload, typeof __VLS_components.elUpload, typeof __VLS_components.ElUpload, typeof __VLS_components.elUpload, ]} */ ;
// @ts-ignore
const __VLS_97 = __VLS_asFunctionalComponent(__VLS_96, new __VLS_96({
    ...{ 'onChange': {} },
    fileList: (__VLS_ctx.files),
    drag: true,
    multiple: true,
    autoUpload: (false),
    accept: ".zip,.html,.css,.js,.map,.json,.png,.jpg,.jpeg,.svg,.ico",
}));
const __VLS_98 = __VLS_97({
    ...{ 'onChange': {} },
    fileList: (__VLS_ctx.files),
    drag: true,
    multiple: true,
    autoUpload: (false),
    accept: ".zip,.html,.css,.js,.map,.json,.png,.jpg,.jpeg,.svg,.ico",
}, ...__VLS_functionalComponentArgsRest(__VLS_97));
let __VLS_100;
let __VLS_101;
let __VLS_102;
const __VLS_103 = {
    onChange: (__VLS_ctx.selectRegularFiles)
};
__VLS_99.slots.default;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
(__VLS_ctx.$t('deploy.drop'));
__VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
(__VLS_ctx.$t('deploy.zipHint'));
var __VLS_99;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "folder-picker" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({});
(__VLS_ctx.folderFiles.length ? __VLS_ctx.$t('deploy.folderSelected', { count: __VLS_ctx.folderFiles.length }) : __VLS_ctx.$t('deploy.orFolder'));
if (__VLS_ctx.folderFiles.length) {
    const __VLS_104 = {}.ElCheckbox;
    /** @type {[typeof __VLS_components.ElCheckbox, typeof __VLS_components.elCheckbox, typeof __VLS_components.ElCheckbox, typeof __VLS_components.elCheckbox, ]} */ ;
    // @ts-ignore
    const __VLS_105 = __VLS_asFunctionalComponent(__VLS_104, new __VLS_104({
        modelValue: (__VLS_ctx.subFilesOnly),
    }));
    const __VLS_106 = __VLS_105({
        modelValue: (__VLS_ctx.subFilesOnly),
    }, ...__VLS_functionalComponentArgsRest(__VLS_105));
    __VLS_107.slots.default;
    (__VLS_ctx.$t('deploy.subFilesOnly'));
    var __VLS_107;
}
const __VLS_108 = {}.ElButton;
/** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
// @ts-ignore
const __VLS_109 = __VLS_asFunctionalComponent(__VLS_108, new __VLS_108({
    ...{ 'onClick': {} },
}));
const __VLS_110 = __VLS_109({
    ...{ 'onClick': {} },
}, ...__VLS_functionalComponentArgsRest(__VLS_109));
let __VLS_112;
let __VLS_113;
let __VLS_114;
const __VLS_115 = {
    onClick: (...[$event]) => {
        __VLS_ctx.folderInput?.click();
    }
};
__VLS_111.slots.default;
(__VLS_ctx.$t('deploy.chooseFolder'));
var __VLS_111;
__VLS_asFunctionalElement(__VLS_intrinsicElements.input)({
    ...{ onChange: (__VLS_ctx.selectFolder) },
    ref: "folderInput",
    type: "file",
    webkitdirectory: true,
    multiple: true,
    hidden: true,
});
/** @type {typeof __VLS_ctx.folderInput} */ ;
var __VLS_95;
const __VLS_116 = {}.ElButton;
/** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
// @ts-ignore
const __VLS_117 = __VLS_asFunctionalComponent(__VLS_116, new __VLS_116({
    ...{ 'onClick': {} },
    type: "primary",
    size: "large",
    loading: (__VLS_ctx.busy),
}));
const __VLS_118 = __VLS_117({
    ...{ 'onClick': {} },
    type: "primary",
    size: "large",
    loading: (__VLS_ctx.busy),
}, ...__VLS_functionalComponentArgsRest(__VLS_117));
let __VLS_120;
let __VLS_121;
let __VLS_122;
const __VLS_123 = {
    onClick: (__VLS_ctx.submit)
};
__VLS_119.slots.default;
(__VLS_ctx.form.mode === 'create' ? __VLS_ctx.$t('deploy.createDeploy') : __VLS_ctx.$t('deploy.replaceBuild'));
var __VLS_119;
if (__VLS_ctx.progressVisible) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({
        ...{ class: "inline-progress" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "progress-heading" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
    (__VLS_ctx.$t('deploy.localProgress'));
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({});
    (__VLS_ctx.uploadPercent);
    const __VLS_124 = {}.ElProgress;
    /** @type {[typeof __VLS_components.ElProgress, typeof __VLS_components.elProgress, ]} */ ;
    // @ts-ignore
    const __VLS_125 = __VLS_asFunctionalComponent(__VLS_124, new __VLS_124({
        percentage: (__VLS_ctx.uploadPercent),
        status: (__VLS_ctx.stageStatus.upload === 'error' ? 'exception' : __VLS_ctx.stageStatus.upload === 'success' ? 'success' : undefined),
    }));
    const __VLS_126 = __VLS_125({
        percentage: (__VLS_ctx.uploadPercent),
        status: (__VLS_ctx.stageStatus.upload === 'error' ? 'exception' : __VLS_ctx.stageStatus.upload === 'success' ? 'success' : undefined),
    }, ...__VLS_functionalComponentArgsRest(__VLS_125));
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "progress-heading remote-heading" },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
    (__VLS_ctx.$t('deploy.remoteProgress'));
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({});
    (__VLS_ctx.remotePercent);
    const __VLS_128 = {}.ElProgress;
    /** @type {[typeof __VLS_components.ElProgress, typeof __VLS_components.elProgress, ]} */ ;
    // @ts-ignore
    const __VLS_129 = __VLS_asFunctionalComponent(__VLS_128, new __VLS_128({
        percentage: (__VLS_ctx.remotePercent),
        status: (__VLS_ctx.stageStatus.remote_upload === 'error' ? 'exception' : __VLS_ctx.stageStatus.remote_upload === 'success' ? 'success' : undefined),
    }));
    const __VLS_130 = __VLS_129({
        percentage: (__VLS_ctx.remotePercent),
        status: (__VLS_ctx.stageStatus.remote_upload === 'error' ? 'exception' : __VLS_ctx.stageStatus.remote_upload === 'success' ? 'success' : undefined),
    }, ...__VLS_functionalComponentArgsRest(__VLS_129));
    if (__VLS_ctx.fileProgress.length) {
        __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
            ...{ class: "file-progress-list" },
        });
        for (const [item] of __VLS_getVForSourceType((__VLS_ctx.fileProgress))) {
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
                key: (item.path),
                ...{ class: "file-progress-row" },
            });
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
            __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
                title: (item.path),
            });
            (item.path);
            __VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
            ((item.size / 1024).toFixed(1));
            __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
                ...{ class: "dual-progress" },
            });
            const __VLS_132 = {}.ElProgress;
            /** @type {[typeof __VLS_components.ElProgress, typeof __VLS_components.elProgress, ]} */ ;
            // @ts-ignore
            const __VLS_133 = __VLS_asFunctionalComponent(__VLS_132, new __VLS_132({
                percentage: (item.percent),
                format: (__VLS_ctx.formatLocalProgress),
                status: (item.status === 'error' ? 'exception' : item.status === 'success' ? 'success' : undefined),
            }));
            const __VLS_134 = __VLS_133({
                percentage: (item.percent),
                format: (__VLS_ctx.formatLocalProgress),
                status: (item.status === 'error' ? 'exception' : item.status === 'success' ? 'success' : undefined),
            }, ...__VLS_functionalComponentArgsRest(__VLS_133));
            const __VLS_136 = {}.ElProgress;
            /** @type {[typeof __VLS_components.ElProgress, typeof __VLS_components.elProgress, ]} */ ;
            // @ts-ignore
            const __VLS_137 = __VLS_asFunctionalComponent(__VLS_136, new __VLS_136({
                percentage: (item.remotePercent),
                format: (__VLS_ctx.formatRemoteProgress),
            }));
            const __VLS_138 = __VLS_137({
                percentage: (item.remotePercent),
                format: (__VLS_ctx.formatRemoteProgress),
            }, ...__VLS_functionalComponentArgsRest(__VLS_137));
        }
    }
    const __VLS_140 = {}.ElSteps;
    /** @type {[typeof __VLS_components.ElSteps, typeof __VLS_components.elSteps, typeof __VLS_components.ElSteps, typeof __VLS_components.elSteps, ]} */ ;
    // @ts-ignore
    const __VLS_141 = __VLS_asFunctionalComponent(__VLS_140, new __VLS_140({
        direction: "vertical",
        active: (__VLS_ctx.progressStages.filter(stage => __VLS_ctx.stageStatus[stage] === 'success').length),
        finishStatus: "success",
        processStatus: "process",
    }));
    const __VLS_142 = __VLS_141({
        direction: "vertical",
        active: (__VLS_ctx.progressStages.filter(stage => __VLS_ctx.stageStatus[stage] === 'success').length),
        finishStatus: "success",
        processStatus: "process",
    }, ...__VLS_functionalComponentArgsRest(__VLS_141));
    __VLS_143.slots.default;
    for (const [stage] of __VLS_getVForSourceType((__VLS_ctx.progressStages))) {
        const __VLS_144 = {}.ElStep;
        /** @type {[typeof __VLS_components.ElStep, typeof __VLS_components.elStep, ]} */ ;
        // @ts-ignore
        const __VLS_145 = __VLS_asFunctionalComponent(__VLS_144, new __VLS_144({
            key: (stage),
            status: (__VLS_ctx.stageStatus[stage]),
            title: (__VLS_ctx.$t(`deploy.stage.${stage}`)),
            description: (__VLS_ctx.stageMessage[stage]),
        }));
        const __VLS_146 = __VLS_145({
            key: (stage),
            status: (__VLS_ctx.stageStatus[stage]),
            title: (__VLS_ctx.$t(`deploy.stage.${stage}`)),
            description: (__VLS_ctx.stageMessage[stage]),
        }, ...__VLS_functionalComponentArgsRest(__VLS_145));
    }
    var __VLS_143;
    if (!__VLS_ctx.busy) {
        const __VLS_148 = {}.ElButton;
        /** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
        // @ts-ignore
        const __VLS_149 = __VLS_asFunctionalComponent(__VLS_148, new __VLS_148({
            ...{ 'onClick': {} },
        }));
        const __VLS_150 = __VLS_149({
            ...{ 'onClick': {} },
        }, ...__VLS_functionalComponentArgsRest(__VLS_149));
        let __VLS_152;
        let __VLS_153;
        let __VLS_154;
        const __VLS_155 = {
            onClick: (...[$event]) => {
                if (!(__VLS_ctx.progressVisible))
                    return;
                if (!(!__VLS_ctx.busy))
                    return;
                __VLS_ctx.progressVisible = false;
            }
        };
        __VLS_151.slots.default;
        (__VLS_ctx.$t('deploy.close'));
        var __VLS_151;
    }
}
var __VLS_27;
var __VLS_23;
/** @type {__VLS_StyleScopedClasses['narrow']} */ ;
/** @type {__VLS_StyleScopedClasses['page-title']} */ ;
/** @type {__VLS_StyleScopedClasses['service-preview']} */ ;
/** @type {__VLS_StyleScopedClasses['preview-grid']} */ ;
/** @type {__VLS_StyleScopedClasses['service-option']} */ ;
/** @type {__VLS_StyleScopedClasses['form-row']} */ ;
/** @type {__VLS_StyleScopedClasses['section-label']} */ ;
/** @type {__VLS_StyleScopedClasses['proxy-row']} */ ;
/** @type {__VLS_StyleScopedClasses['folder-picker']} */ ;
/** @type {__VLS_StyleScopedClasses['inline-progress']} */ ;
/** @type {__VLS_StyleScopedClasses['progress-heading']} */ ;
/** @type {__VLS_StyleScopedClasses['progress-heading']} */ ;
/** @type {__VLS_StyleScopedClasses['remote-heading']} */ ;
/** @type {__VLS_StyleScopedClasses['file-progress-list']} */ ;
/** @type {__VLS_StyleScopedClasses['file-progress-row']} */ ;
/** @type {__VLS_StyleScopedClasses['dual-progress']} */ ;
var __VLS_dollars;
const __VLS_self = (await import('vue')).defineComponent({
    setup() {
        return {
            form: form,
            files: files,
            folderFiles: folderFiles,
            folderInput: folderInput,
            subFilesOnly: subFilesOnly,
            fileProgress: fileProgress,
            busy: busy,
            services: services,
            selectedService: selectedService,
            previewSelection: previewSelection,
            previewService: previewService,
            progressVisible: progressVisible,
            uploadPercent: uploadPercent,
            remotePercent: remotePercent,
            stageStatus: stageStatus,
            stageMessage: stageMessage,
            progressStages: progressStages,
            scanLoading: scanLoading,
            addProxy: addProxy,
            removeProxy: removeProxy,
            submit: submit,
            selectFolder: selectFolder,
            selectRegularFiles: selectRegularFiles,
            formatLocalProgress: formatLocalProgress,
            formatRemoteProgress: formatRemoteProgress,
            serviceKey: serviceKey,
            chooseService: chooseService,
        };
    },
    __typeEmits: {},
    __typeProps: {},
});
export default (await import('vue')).defineComponent({
    setup() {
        return {};
    },
    __typeEmits: {},
    __typeProps: {},
});
; /* PartiallyEnd: #4569/main.vue */
