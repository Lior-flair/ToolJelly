import { onMounted, ref } from 'vue';
import { ElMessage } from 'element-plus';
import { api, messageOf } from '../api';
import { useI18n } from 'vue-i18n';
const props = defineProps();
const { t } = useI18n();
const __VLS_emit = defineEmits();
const blocks = ref([]);
const files = ref([]);
const loading = ref(false);
const activeTab = ref('services');
const code = ref();
const editing = ref();
const newRoot = ref('');
const selectedFile = ref();
const draft = ref('');
const feedback = ref();
const checkToken = ref('');
const checking = ref(false);
const reloading = ref(false);
const sortByPort = (a, b) => a.listenPort - b.listenPort;
const sortByRoot = (a, b) => (a.rootPath || '').localeCompare(b.rootPath || '');
async function load() {
    loading.value = true;
    try {
        const [blockResponse, fileResponse] = await Promise.all([
            api.get(`/servers/${props.server.id}/nginx`),
            api.get(`/servers/${props.server.id}/nginx/files`),
        ]);
        blocks.value = blockResponse.data;
        files.value = fileResponse.data;
        if (selectedFile.value)
            selectFile(files.value.find(file => file.path === selectedFile.value?.path) || files.value[0]);
    }
    catch (e) {
        ElMessage.error(messageOf(e));
    }
    finally {
        loading.value = false;
    }
}
function edit(block) { editing.value = block; newRoot.value = block.rootPath; }
async function saveRoot() {
    if (!editing.value)
        return;
    try {
        const { data } = await api.put(`/servers/${props.server.id}/nginx/root`, { file: editing.value.file, index: editing.value.index, oldRoot: editing.value.rootPath, newRoot: newRoot.value });
        ElMessage.success(t('nginx.updated'));
        checkToken.value = '';
        editing.value = undefined;
        await load();
    }
    catch (e) {
        ElMessage.error(messageOf(e));
    }
}
function selectFile(file) {
    selectedFile.value = file;
    draft.value = file?.content || '';
}
function resetFile() {
    draft.value = selectedFile.value?.content || '';
}
async function saveFile() {
    if (!selectedFile.value)
        return;
    try {
        const { data } = await api.put(`/servers/${props.server.id}/nginx/files`, { path: selectedFile.value.path, content: draft.value });
        checkToken.value = '';
        ElMessage.success(t('nginx.fileSaved'));
        await load();
    }
    catch (error) {
        if (error?.response?.data?.testOutput)
            feedback.value = error.response.data;
        ElMessage.error(messageOf(error));
    }
}
async function checkConfig() {
    checking.value = true;
    checkToken.value = '';
    try {
        const { data } = await api.post(`/servers/${props.server.id}/nginx/check`);
        feedback.value = { testOutput: data.output, reloadOutput: '' };
        if (data.success) {
            checkToken.value = data.token;
            ElMessage.success(t('nginx.checkPassed'));
        }
        else {
            ElMessage.error(t('nginx.checkFailed'));
        }
    }
    catch (error) {
        ElMessage.error(messageOf(error));
    }
    finally {
        checking.value = false;
    }
}
async function reloadConfig() {
    if (!checkToken.value)
        return;
    reloading.value = true;
    try {
        const { data } = await api.post(`/servers/${props.server.id}/nginx/reload`, { token: checkToken.value });
        feedback.value = { testOutput: feedback.value?.testOutput || '', reloadOutput: data.output || t('nginx.reloadComplete') };
        checkToken.value = '';
        ElMessage.success(t('nginx.reloadComplete'));
        await load();
    }
    catch (error) {
        checkToken.value = '';
        ElMessage.error(messageOf(error));
    }
    finally {
        reloading.value = false;
    }
}
onMounted(load);
debugger; /* PartiallyEnd: #3632/scriptSetup.vue */
const __VLS_ctx = {};
let __VLS_components;
let __VLS_directives;
__VLS_asFunctionalElement(__VLS_intrinsicElements.section, __VLS_intrinsicElements.section)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "page-title" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.h1, __VLS_intrinsicElements.h1)({});
(__VLS_ctx.$t('nginx.title'));
__VLS_asFunctionalElement(__VLS_intrinsicElements.p, __VLS_intrinsicElements.p)({});
(__VLS_ctx.$t('nginx.subtitle', { ip: __VLS_ctx.server.ip }));
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "actions" },
});
const __VLS_0 = {}.ElButton;
/** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent(__VLS_0, new __VLS_0({
    ...{ 'onClick': {} },
    loading: (__VLS_ctx.checking),
}));
const __VLS_2 = __VLS_1({
    ...{ 'onClick': {} },
    loading: (__VLS_ctx.checking),
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
let __VLS_4;
let __VLS_5;
let __VLS_6;
const __VLS_7 = {
    onClick: (__VLS_ctx.checkConfig)
};
__VLS_3.slots.default;
(__VLS_ctx.$t('nginx.check'));
var __VLS_3;
const __VLS_8 = {}.ElButton;
/** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
// @ts-ignore
const __VLS_9 = __VLS_asFunctionalComponent(__VLS_8, new __VLS_8({
    ...{ 'onClick': {} },
    type: "success",
    disabled: (!__VLS_ctx.checkToken),
    loading: (__VLS_ctx.reloading),
}));
const __VLS_10 = __VLS_9({
    ...{ 'onClick': {} },
    type: "success",
    disabled: (!__VLS_ctx.checkToken),
    loading: (__VLS_ctx.reloading),
}, ...__VLS_functionalComponentArgsRest(__VLS_9));
let __VLS_12;
let __VLS_13;
let __VLS_14;
const __VLS_15 = {
    onClick: (__VLS_ctx.reloadConfig)
};
__VLS_11.slots.default;
(__VLS_ctx.$t('nginx.reloadConfig'));
var __VLS_11;
const __VLS_16 = {}.ElButton;
/** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
// @ts-ignore
const __VLS_17 = __VLS_asFunctionalComponent(__VLS_16, new __VLS_16({
    ...{ 'onClick': {} },
    type: "primary",
}));
const __VLS_18 = __VLS_17({
    ...{ 'onClick': {} },
    type: "primary",
}, ...__VLS_functionalComponentArgsRest(__VLS_17));
let __VLS_20;
let __VLS_21;
let __VLS_22;
const __VLS_23 = {
    onClick: (...[$event]) => {
        __VLS_ctx.$emit('deploy');
    }
};
__VLS_19.slots.default;
(__VLS_ctx.$t('nginx.newService'));
var __VLS_19;
const __VLS_24 = {}.ElTabs;
/** @type {[typeof __VLS_components.ElTabs, typeof __VLS_components.elTabs, typeof __VLS_components.ElTabs, typeof __VLS_components.elTabs, ]} */ ;
// @ts-ignore
const __VLS_25 = __VLS_asFunctionalComponent(__VLS_24, new __VLS_24({
    modelValue: (__VLS_ctx.activeTab),
    ...{ class: "nginx-tabs" },
}));
const __VLS_26 = __VLS_25({
    modelValue: (__VLS_ctx.activeTab),
    ...{ class: "nginx-tabs" },
}, ...__VLS_functionalComponentArgsRest(__VLS_25));
__VLS_27.slots.default;
const __VLS_28 = {}.ElTabPane;
/** @type {[typeof __VLS_components.ElTabPane, typeof __VLS_components.elTabPane, typeof __VLS_components.ElTabPane, typeof __VLS_components.elTabPane, ]} */ ;
// @ts-ignore
const __VLS_29 = __VLS_asFunctionalComponent(__VLS_28, new __VLS_28({
    label: (__VLS_ctx.$t('nginx.serviceList')),
    name: "services",
}));
const __VLS_30 = __VLS_29({
    label: (__VLS_ctx.$t('nginx.serviceList')),
    name: "services",
}, ...__VLS_functionalComponentArgsRest(__VLS_29));
__VLS_31.slots.default;
const __VLS_32 = {}.ElTable;
/** @type {[typeof __VLS_components.ElTable, typeof __VLS_components.elTable, typeof __VLS_components.ElTable, typeof __VLS_components.elTable, ]} */ ;
// @ts-ignore
const __VLS_33 = __VLS_asFunctionalComponent(__VLS_32, new __VLS_32({
    data: (__VLS_ctx.blocks),
    emptyText: (__VLS_ctx.$t('nginx.empty')),
}));
const __VLS_34 = __VLS_33({
    data: (__VLS_ctx.blocks),
    emptyText: (__VLS_ctx.$t('nginx.empty')),
}, ...__VLS_functionalComponentArgsRest(__VLS_33));
__VLS_asFunctionalDirective(__VLS_directives.vLoading)(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.loading) }, null, null);
__VLS_35.slots.default;
const __VLS_36 = {}.ElTableColumn;
/** @type {[typeof __VLS_components.ElTableColumn, typeof __VLS_components.elTableColumn, ]} */ ;
// @ts-ignore
const __VLS_37 = __VLS_asFunctionalComponent(__VLS_36, new __VLS_36({
    prop: "listenPort",
    label: (__VLS_ctx.$t('nginx.port')),
    width: "120",
    sortable: true,
    sortMethod: (__VLS_ctx.sortByPort),
}));
const __VLS_38 = __VLS_37({
    prop: "listenPort",
    label: (__VLS_ctx.$t('nginx.port')),
    width: "120",
    sortable: true,
    sortMethod: (__VLS_ctx.sortByPort),
}, ...__VLS_functionalComponentArgsRest(__VLS_37));
const __VLS_40 = {}.ElTableColumn;
/** @type {[typeof __VLS_components.ElTableColumn, typeof __VLS_components.elTableColumn, typeof __VLS_components.ElTableColumn, typeof __VLS_components.elTableColumn, ]} */ ;
// @ts-ignore
const __VLS_41 = __VLS_asFunctionalComponent(__VLS_40, new __VLS_40({
    prop: "rootPath",
    label: (__VLS_ctx.$t('nginx.root')),
    sortable: true,
    sortMethod: (__VLS_ctx.sortByRoot),
}));
const __VLS_42 = __VLS_41({
    prop: "rootPath",
    label: (__VLS_ctx.$t('nginx.root')),
    sortable: true,
    sortMethod: (__VLS_ctx.sortByRoot),
}, ...__VLS_functionalComponentArgsRest(__VLS_41));
__VLS_43.slots.default;
{
    const { default: __VLS_thisSlot } = __VLS_43.slots;
    const [{ row }] = __VLS_getSlotParams(__VLS_thisSlot);
    __VLS_asFunctionalElement(__VLS_intrinsicElements.code, __VLS_intrinsicElements.code)({});
    (row.rootPath || '—');
}
var __VLS_43;
const __VLS_44 = {}.ElTableColumn;
/** @type {[typeof __VLS_components.ElTableColumn, typeof __VLS_components.elTableColumn, typeof __VLS_components.ElTableColumn, typeof __VLS_components.elTableColumn, ]} */ ;
// @ts-ignore
const __VLS_45 = __VLS_asFunctionalComponent(__VLS_44, new __VLS_44({
    label: (__VLS_ctx.$t('nginx.proxy')),
    width: "150",
}));
const __VLS_46 = __VLS_45({
    label: (__VLS_ctx.$t('nginx.proxy')),
    width: "150",
}, ...__VLS_functionalComponentArgsRest(__VLS_45));
__VLS_47.slots.default;
{
    const { default: __VLS_thisSlot } = __VLS_47.slots;
    const [{ row }] = __VLS_getSlotParams(__VLS_thisSlot);
    const __VLS_48 = {}.ElTag;
    /** @type {[typeof __VLS_components.ElTag, typeof __VLS_components.elTag, typeof __VLS_components.ElTag, typeof __VLS_components.elTag, ]} */ ;
    // @ts-ignore
    const __VLS_49 = __VLS_asFunctionalComponent(__VLS_48, new __VLS_48({
        type: (row.hasProxy ? 'success' : 'info'),
    }));
    const __VLS_50 = __VLS_49({
        type: (row.hasProxy ? 'success' : 'info'),
    }, ...__VLS_functionalComponentArgsRest(__VLS_49));
    __VLS_51.slots.default;
    (row.hasProxy ? __VLS_ctx.$t('nginx.enabled') : __VLS_ctx.$t('common.none'));
    var __VLS_51;
}
var __VLS_47;
const __VLS_52 = {}.ElTableColumn;
/** @type {[typeof __VLS_components.ElTableColumn, typeof __VLS_components.elTableColumn, typeof __VLS_components.ElTableColumn, typeof __VLS_components.elTableColumn, ]} */ ;
// @ts-ignore
const __VLS_53 = __VLS_asFunctionalComponent(__VLS_52, new __VLS_52({
    label: (__VLS_ctx.$t('common.actions')),
    width: "230",
    align: "right",
}));
const __VLS_54 = __VLS_53({
    label: (__VLS_ctx.$t('common.actions')),
    width: "230",
    align: "right",
}, ...__VLS_functionalComponentArgsRest(__VLS_53));
__VLS_55.slots.default;
{
    const { default: __VLS_thisSlot } = __VLS_55.slots;
    const [{ row }] = __VLS_getSlotParams(__VLS_thisSlot);
    const __VLS_56 = {}.ElButton;
    /** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
    // @ts-ignore
    const __VLS_57 = __VLS_asFunctionalComponent(__VLS_56, new __VLS_56({
        ...{ 'onClick': {} },
        text: true,
    }));
    const __VLS_58 = __VLS_57({
        ...{ 'onClick': {} },
        text: true,
    }, ...__VLS_functionalComponentArgsRest(__VLS_57));
    let __VLS_60;
    let __VLS_61;
    let __VLS_62;
    const __VLS_63 = {
        onClick: (...[$event]) => {
            __VLS_ctx.code = row;
        }
    };
    __VLS_59.slots.default;
    (__VLS_ctx.$t('nginx.config'));
    var __VLS_59;
    const __VLS_64 = {}.ElButton;
    /** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
    // @ts-ignore
    const __VLS_65 = __VLS_asFunctionalComponent(__VLS_64, new __VLS_64({
        ...{ 'onClick': {} },
        type: "primary",
        plain: true,
    }));
    const __VLS_66 = __VLS_65({
        ...{ 'onClick': {} },
        type: "primary",
        plain: true,
    }, ...__VLS_functionalComponentArgsRest(__VLS_65));
    let __VLS_68;
    let __VLS_69;
    let __VLS_70;
    const __VLS_71 = {
        onClick: (...[$event]) => {
            __VLS_ctx.edit(row);
        }
    };
    __VLS_67.slots.default;
    (__VLS_ctx.$t('nginx.editRoot'));
    var __VLS_67;
}
var __VLS_55;
var __VLS_35;
var __VLS_31;
const __VLS_72 = {}.ElTabPane;
/** @type {[typeof __VLS_components.ElTabPane, typeof __VLS_components.elTabPane, typeof __VLS_components.ElTabPane, typeof __VLS_components.elTabPane, ]} */ ;
// @ts-ignore
const __VLS_73 = __VLS_asFunctionalComponent(__VLS_72, new __VLS_72({
    label: (__VLS_ctx.$t('nginx.sourceFiles')),
    name: "files",
}));
const __VLS_74 = __VLS_73({
    label: (__VLS_ctx.$t('nginx.sourceFiles')),
    name: "files",
}, ...__VLS_functionalComponentArgsRest(__VLS_73));
__VLS_75.slots.default;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "source-browser" },
});
__VLS_asFunctionalDirective(__VLS_directives.vLoading)(null, { ...__VLS_directiveBindingRestFields, value: (__VLS_ctx.loading) }, null, null);
__VLS_asFunctionalElement(__VLS_intrinsicElements.aside, __VLS_intrinsicElements.aside)({
    ...{ class: "file-tree" },
});
for (const [file] of __VLS_getVForSourceType((__VLS_ctx.files))) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.button, __VLS_intrinsicElements.button)({
        ...{ onClick: (...[$event]) => {
                __VLS_ctx.selectFile(file);
            } },
        key: (file.path),
        ...{ class: ({ active: __VLS_ctx.selectedFile?.path === file.path }) },
    });
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({});
    (file.path.split('/').pop());
    __VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
    (file.path);
}
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "file-editor" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "editor-toolbar" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.code, __VLS_intrinsicElements.code)({});
(__VLS_ctx.selectedFile?.path || __VLS_ctx.$t('nginx.selectFile'));
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "actions" },
});
const __VLS_76 = {}.ElButton;
/** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
// @ts-ignore
const __VLS_77 = __VLS_asFunctionalComponent(__VLS_76, new __VLS_76({
    ...{ 'onClick': {} },
    disabled: (!__VLS_ctx.selectedFile),
}));
const __VLS_78 = __VLS_77({
    ...{ 'onClick': {} },
    disabled: (!__VLS_ctx.selectedFile),
}, ...__VLS_functionalComponentArgsRest(__VLS_77));
let __VLS_80;
let __VLS_81;
let __VLS_82;
const __VLS_83 = {
    onClick: (__VLS_ctx.resetFile)
};
__VLS_79.slots.default;
(__VLS_ctx.$t('nginx.reset'));
var __VLS_79;
const __VLS_84 = {}.ElButton;
/** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
// @ts-ignore
const __VLS_85 = __VLS_asFunctionalComponent(__VLS_84, new __VLS_84({
    ...{ 'onClick': {} },
    type: "primary",
    disabled: (!__VLS_ctx.selectedFile || __VLS_ctx.draft === __VLS_ctx.selectedFile.content),
}));
const __VLS_86 = __VLS_85({
    ...{ 'onClick': {} },
    type: "primary",
    disabled: (!__VLS_ctx.selectedFile || __VLS_ctx.draft === __VLS_ctx.selectedFile.content),
}, ...__VLS_functionalComponentArgsRest(__VLS_85));
let __VLS_88;
let __VLS_89;
let __VLS_90;
const __VLS_91 = {
    onClick: (__VLS_ctx.saveFile)
};
__VLS_87.slots.default;
(__VLS_ctx.$t('nginx.save'));
var __VLS_87;
const __VLS_92 = {}.ElInput;
/** @type {[typeof __VLS_components.ElInput, typeof __VLS_components.elInput, ]} */ ;
// @ts-ignore
const __VLS_93 = __VLS_asFunctionalComponent(__VLS_92, new __VLS_92({
    modelValue: (__VLS_ctx.draft),
    type: "textarea",
    rows: (25),
    resize: "none",
    disabled: (!__VLS_ctx.selectedFile),
}));
const __VLS_94 = __VLS_93({
    modelValue: (__VLS_ctx.draft),
    type: "textarea",
    rows: (25),
    resize: "none",
    disabled: (!__VLS_ctx.selectedFile),
}, ...__VLS_functionalComponentArgsRest(__VLS_93));
var __VLS_75;
var __VLS_27;
const __VLS_96 = {}.ElDialog;
/** @type {[typeof __VLS_components.ElDialog, typeof __VLS_components.elDialog, typeof __VLS_components.ElDialog, typeof __VLS_components.elDialog, ]} */ ;
// @ts-ignore
const __VLS_97 = __VLS_asFunctionalComponent(__VLS_96, new __VLS_96({
    ...{ 'onClose': {} },
    modelValue: (!!__VLS_ctx.code),
    title: (__VLS_ctx.$t('nginx.config')),
    width: "720px",
}));
const __VLS_98 = __VLS_97({
    ...{ 'onClose': {} },
    modelValue: (!!__VLS_ctx.code),
    title: (__VLS_ctx.$t('nginx.config')),
    width: "720px",
}, ...__VLS_functionalComponentArgsRest(__VLS_97));
let __VLS_100;
let __VLS_101;
let __VLS_102;
const __VLS_103 = {
    onClose: (...[$event]) => {
        __VLS_ctx.code = undefined;
    }
};
__VLS_99.slots.default;
__VLS_asFunctionalElement(__VLS_intrinsicElements.pre, __VLS_intrinsicElements.pre)({
    ...{ class: "config-code" },
});
(__VLS_ctx.code?.raw);
var __VLS_99;
const __VLS_104 = {}.ElDialog;
/** @type {[typeof __VLS_components.ElDialog, typeof __VLS_components.elDialog, typeof __VLS_components.ElDialog, typeof __VLS_components.elDialog, ]} */ ;
// @ts-ignore
const __VLS_105 = __VLS_asFunctionalComponent(__VLS_104, new __VLS_104({
    ...{ 'onClose': {} },
    modelValue: (!!__VLS_ctx.editing),
    title: (__VLS_ctx.$t('nginx.editTitle')),
    width: "480px",
}));
const __VLS_106 = __VLS_105({
    ...{ 'onClose': {} },
    modelValue: (!!__VLS_ctx.editing),
    title: (__VLS_ctx.$t('nginx.editTitle')),
    width: "480px",
}, ...__VLS_functionalComponentArgsRest(__VLS_105));
let __VLS_108;
let __VLS_109;
let __VLS_110;
const __VLS_111 = {
    onClose: (...[$event]) => {
        __VLS_ctx.editing = undefined;
    }
};
__VLS_107.slots.default;
const __VLS_112 = {}.ElAlert;
/** @type {[typeof __VLS_components.ElAlert, typeof __VLS_components.elAlert, ]} */ ;
// @ts-ignore
const __VLS_113 = __VLS_asFunctionalComponent(__VLS_112, new __VLS_112({
    type: "warning",
    closable: (false),
    title: (__VLS_ctx.$t('nginx.editWarning')),
}));
const __VLS_114 = __VLS_113({
    type: "warning",
    closable: (false),
    title: (__VLS_ctx.$t('nginx.editWarning')),
}, ...__VLS_functionalComponentArgsRest(__VLS_113));
const __VLS_116 = {}.ElForm;
/** @type {[typeof __VLS_components.ElForm, typeof __VLS_components.elForm, typeof __VLS_components.ElForm, typeof __VLS_components.elForm, ]} */ ;
// @ts-ignore
const __VLS_117 = __VLS_asFunctionalComponent(__VLS_116, new __VLS_116({
    labelPosition: "top",
}));
const __VLS_118 = __VLS_117({
    labelPosition: "top",
}, ...__VLS_functionalComponentArgsRest(__VLS_117));
__VLS_119.slots.default;
const __VLS_120 = {}.ElFormItem;
/** @type {[typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, typeof __VLS_components.ElFormItem, typeof __VLS_components.elFormItem, ]} */ ;
// @ts-ignore
const __VLS_121 = __VLS_asFunctionalComponent(__VLS_120, new __VLS_120({
    label: (__VLS_ctx.$t('nginx.root')),
}));
const __VLS_122 = __VLS_121({
    label: (__VLS_ctx.$t('nginx.root')),
}, ...__VLS_functionalComponentArgsRest(__VLS_121));
__VLS_123.slots.default;
const __VLS_124 = {}.ElInput;
/** @type {[typeof __VLS_components.ElInput, typeof __VLS_components.elInput, ]} */ ;
// @ts-ignore
const __VLS_125 = __VLS_asFunctionalComponent(__VLS_124, new __VLS_124({
    modelValue: (__VLS_ctx.newRoot),
}));
const __VLS_126 = __VLS_125({
    modelValue: (__VLS_ctx.newRoot),
}, ...__VLS_functionalComponentArgsRest(__VLS_125));
var __VLS_123;
var __VLS_119;
{
    const { footer: __VLS_thisSlot } = __VLS_107.slots;
    const __VLS_128 = {}.ElButton;
    /** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
    // @ts-ignore
    const __VLS_129 = __VLS_asFunctionalComponent(__VLS_128, new __VLS_128({
        ...{ 'onClick': {} },
    }));
    const __VLS_130 = __VLS_129({
        ...{ 'onClick': {} },
    }, ...__VLS_functionalComponentArgsRest(__VLS_129));
    let __VLS_132;
    let __VLS_133;
    let __VLS_134;
    const __VLS_135 = {
        onClick: (...[$event]) => {
            __VLS_ctx.editing = undefined;
        }
    };
    __VLS_131.slots.default;
    (__VLS_ctx.$t('common.cancel'));
    var __VLS_131;
    const __VLS_136 = {}.ElButton;
    /** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
    // @ts-ignore
    const __VLS_137 = __VLS_asFunctionalComponent(__VLS_136, new __VLS_136({
        ...{ 'onClick': {} },
        type: "primary",
    }));
    const __VLS_138 = __VLS_137({
        ...{ 'onClick': {} },
        type: "primary",
    }, ...__VLS_functionalComponentArgsRest(__VLS_137));
    let __VLS_140;
    let __VLS_141;
    let __VLS_142;
    const __VLS_143 = {
        onClick: (__VLS_ctx.saveRoot)
    };
    __VLS_139.slots.default;
    (__VLS_ctx.$t('nginx.validateSave'));
    var __VLS_139;
}
var __VLS_107;
const __VLS_144 = {}.ElDialog;
/** @type {[typeof __VLS_components.ElDialog, typeof __VLS_components.elDialog, typeof __VLS_components.ElDialog, typeof __VLS_components.elDialog, ]} */ ;
// @ts-ignore
const __VLS_145 = __VLS_asFunctionalComponent(__VLS_144, new __VLS_144({
    ...{ 'onClose': {} },
    modelValue: (!!__VLS_ctx.feedback),
    title: (__VLS_ctx.$t('nginx.validationResult')),
    width: "680px",
}));
const __VLS_146 = __VLS_145({
    ...{ 'onClose': {} },
    modelValue: (!!__VLS_ctx.feedback),
    title: (__VLS_ctx.$t('nginx.validationResult')),
    width: "680px",
}, ...__VLS_functionalComponentArgsRest(__VLS_145));
let __VLS_148;
let __VLS_149;
let __VLS_150;
const __VLS_151 = {
    onClose: (...[$event]) => {
        __VLS_ctx.feedback = undefined;
    }
};
__VLS_147.slots.default;
__VLS_asFunctionalElement(__VLS_intrinsicElements.h4, __VLS_intrinsicElements.h4)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.pre, __VLS_intrinsicElements.pre)({
    ...{ class: "command-output" },
});
(__VLS_ctx.feedback?.testOutput || '—');
__VLS_asFunctionalElement(__VLS_intrinsicElements.h4, __VLS_intrinsicElements.h4)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.pre, __VLS_intrinsicElements.pre)({
    ...{ class: "command-output" },
});
(__VLS_ctx.feedback?.reloadOutput || __VLS_ctx.$t('nginx.reloadBlocked'));
var __VLS_147;
/** @type {__VLS_StyleScopedClasses['page-title']} */ ;
/** @type {__VLS_StyleScopedClasses['actions']} */ ;
/** @type {__VLS_StyleScopedClasses['nginx-tabs']} */ ;
/** @type {__VLS_StyleScopedClasses['source-browser']} */ ;
/** @type {__VLS_StyleScopedClasses['file-tree']} */ ;
/** @type {__VLS_StyleScopedClasses['active']} */ ;
/** @type {__VLS_StyleScopedClasses['file-editor']} */ ;
/** @type {__VLS_StyleScopedClasses['editor-toolbar']} */ ;
/** @type {__VLS_StyleScopedClasses['actions']} */ ;
/** @type {__VLS_StyleScopedClasses['config-code']} */ ;
/** @type {__VLS_StyleScopedClasses['command-output']} */ ;
/** @type {__VLS_StyleScopedClasses['command-output']} */ ;
var __VLS_dollars;
const __VLS_self = (await import('vue')).defineComponent({
    setup() {
        return {
            blocks: blocks,
            files: files,
            loading: loading,
            activeTab: activeTab,
            code: code,
            editing: editing,
            newRoot: newRoot,
            selectedFile: selectedFile,
            draft: draft,
            feedback: feedback,
            checkToken: checkToken,
            checking: checking,
            reloading: reloading,
            sortByPort: sortByPort,
            sortByRoot: sortByRoot,
            edit: edit,
            saveRoot: saveRoot,
            selectFile: selectFile,
            resetFile: resetFile,
            saveFile: saveFile,
            checkConfig: checkConfig,
            reloadConfig: reloadConfig,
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
