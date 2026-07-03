import { computed, onMounted, reactive, ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import { api, messageOf } from '../api';
import { useI18n } from 'vue-i18n';
const props = defineProps();
const emit = defineEmits();
const { t } = useI18n();
const form = reactive({ mode: 'create', port: 80, root: '/var/www/app', proxies: [{ path: '/api/', target: 'http://127.0.0.1:3000' }] });
const files = ref([]);
const busy = ref(false);
const services = ref([]);
const selectedService = ref('');
const previewSelection = ref('');
const previewService = computed(() => services.value.find(service => serviceKey(service) === previewSelection.value));
const scanLoading = ref(false);
function addProxy() { form.proxies.push({ path: '/', target: '' }); }
function removeProxy(index) { form.proxies.splice(index, 1); }
async function submit() {
    if (!files.value.length) {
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
        files.value.forEach(file => file.raw && body.append('files', file.raw));
        await api.post(`/servers/${props.server.id}/deploy`, body, { timeout: 30 * 60_000 });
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
            placeholder: (__VLS_ctx.$t('deploy.selectReference')),
            ...{ style: {} },
        }));
        const __VLS_6 = __VLS_5({
            modelValue: (__VLS_ctx.previewSelection),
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
        placeholder: (__VLS_ctx.$t('deploy.selectExisting')),
        ...{ style: {} },
    }));
    const __VLS_42 = __VLS_41({
        ...{ 'onChange': {} },
        modelValue: (__VLS_ctx.selectedService),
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
    fileList: (__VLS_ctx.files),
    drag: true,
    multiple: true,
    autoUpload: (false),
    accept: ".zip,.html,.css,.js,.map,.json,.png,.jpg,.jpeg,.svg,.ico",
}));
const __VLS_98 = __VLS_97({
    fileList: (__VLS_ctx.files),
    drag: true,
    multiple: true,
    autoUpload: (false),
    accept: ".zip,.html,.css,.js,.map,.json,.png,.jpg,.jpeg,.svg,.ico",
}, ...__VLS_functionalComponentArgsRest(__VLS_97));
__VLS_99.slots.default;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
(__VLS_ctx.$t('deploy.drop'));
__VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
(__VLS_ctx.$t('deploy.zipHint'));
var __VLS_99;
var __VLS_95;
const __VLS_100 = {}.ElButton;
/** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
// @ts-ignore
const __VLS_101 = __VLS_asFunctionalComponent(__VLS_100, new __VLS_100({
    ...{ 'onClick': {} },
    type: "primary",
    size: "large",
    loading: (__VLS_ctx.busy),
}));
const __VLS_102 = __VLS_101({
    ...{ 'onClick': {} },
    type: "primary",
    size: "large",
    loading: (__VLS_ctx.busy),
}, ...__VLS_functionalComponentArgsRest(__VLS_101));
let __VLS_104;
let __VLS_105;
let __VLS_106;
const __VLS_107 = {
    onClick: (__VLS_ctx.submit)
};
__VLS_103.slots.default;
(__VLS_ctx.form.mode === 'create' ? __VLS_ctx.$t('deploy.createDeploy') : __VLS_ctx.$t('deploy.replaceBuild'));
var __VLS_103;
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
var __VLS_dollars;
const __VLS_self = (await import('vue')).defineComponent({
    setup() {
        return {
            form: form,
            files: files,
            busy: busy,
            services: services,
            selectedService: selectedService,
            previewSelection: previewSelection,
            previewService: previewService,
            scanLoading: scanLoading,
            addProxy: addProxy,
            removeProxy: removeProxy,
            submit: submit,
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
