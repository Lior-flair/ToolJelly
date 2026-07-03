import { ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { ElMessage } from 'element-plus';
import { api, messageOf } from './api';
import ServerList from './components/ServerList.vue';
import NginxDashboard from './components/NginxDashboard.vue';
import DeploymentForm from './components/DeploymentForm.vue';
const selected = ref();
const active = ref('servers');
const refreshKey = ref(0);
const token = ref(sessionStorage.getItem('adminToken') || '');
const { locale, t } = useI18n();
function selectServer(server) {
    selected.value = server;
    active.value = 'nginx';
}
function saveToken() {
    sessionStorage.setItem('adminToken', token.value);
}
function changeLocale(value) {
    locale.value = value;
    localStorage.setItem('locale', value);
}
async function disconnect() {
    if (!selected.value)
        return;
    try {
        await api.delete(`/servers/${selected.value.id}/connect`);
        selected.value = undefined;
        active.value = 'servers';
        ElMessage.success(t('server.disconnected'));
    }
    catch (error) {
        ElMessage.error(messageOf(error));
    }
}
debugger; /* PartiallyEnd: #3632/scriptSetup.vue */
const __VLS_ctx = {};
let __VLS_components;
let __VLS_directives;
const __VLS_0 = {}.ElContainer;
/** @type {[typeof __VLS_components.ElContainer, typeof __VLS_components.elContainer, typeof __VLS_components.ElContainer, typeof __VLS_components.elContainer, ]} */ ;
// @ts-ignore
const __VLS_1 = __VLS_asFunctionalComponent(__VLS_0, new __VLS_0({
    ...{ class: "shell" },
}));
const __VLS_2 = __VLS_1({
    ...{ class: "shell" },
}, ...__VLS_functionalComponentArgsRest(__VLS_1));
var __VLS_4 = {};
__VLS_3.slots.default;
const __VLS_5 = {}.ElAside;
/** @type {[typeof __VLS_components.ElAside, typeof __VLS_components.elAside, typeof __VLS_components.ElAside, typeof __VLS_components.elAside, ]} */ ;
// @ts-ignore
const __VLS_6 = __VLS_asFunctionalComponent(__VLS_5, new __VLS_5({
    width: "224px",
}));
const __VLS_7 = __VLS_6({
    width: "224px",
}, ...__VLS_functionalComponentArgsRest(__VLS_6));
__VLS_8.slots.default;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "brand" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
    ...{ class: "brand-mark" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({});
const __VLS_9 = {}.ElMenu;
/** @type {[typeof __VLS_components.ElMenu, typeof __VLS_components.elMenu, typeof __VLS_components.ElMenu, typeof __VLS_components.elMenu, ]} */ ;
// @ts-ignore
const __VLS_10 = __VLS_asFunctionalComponent(__VLS_9, new __VLS_9({
    ...{ 'onSelect': {} },
    defaultActive: (__VLS_ctx.active),
}));
const __VLS_11 = __VLS_10({
    ...{ 'onSelect': {} },
    defaultActive: (__VLS_ctx.active),
}, ...__VLS_functionalComponentArgsRest(__VLS_10));
let __VLS_13;
let __VLS_14;
let __VLS_15;
const __VLS_16 = {
    onSelect: (...[$event]) => {
        __VLS_ctx.active = $event;
    }
};
__VLS_12.slots.default;
const __VLS_17 = {}.ElMenuItem;
/** @type {[typeof __VLS_components.ElMenuItem, typeof __VLS_components.elMenuItem, typeof __VLS_components.ElMenuItem, typeof __VLS_components.elMenuItem, ]} */ ;
// @ts-ignore
const __VLS_18 = __VLS_asFunctionalComponent(__VLS_17, new __VLS_17({
    index: "servers",
}));
const __VLS_19 = __VLS_18({
    index: "servers",
}, ...__VLS_functionalComponentArgsRest(__VLS_18));
__VLS_20.slots.default;
(__VLS_ctx.$t('nav.servers'));
var __VLS_20;
const __VLS_21 = {}.ElMenuItem;
/** @type {[typeof __VLS_components.ElMenuItem, typeof __VLS_components.elMenuItem, typeof __VLS_components.ElMenuItem, typeof __VLS_components.elMenuItem, ]} */ ;
// @ts-ignore
const __VLS_22 = __VLS_asFunctionalComponent(__VLS_21, new __VLS_21({
    index: "nginx",
    disabled: (!__VLS_ctx.selected),
}));
const __VLS_23 = __VLS_22({
    index: "nginx",
    disabled: (!__VLS_ctx.selected),
}, ...__VLS_functionalComponentArgsRest(__VLS_22));
__VLS_24.slots.default;
(__VLS_ctx.$t('nav.nginx'));
var __VLS_24;
const __VLS_25 = {}.ElMenuItem;
/** @type {[typeof __VLS_components.ElMenuItem, typeof __VLS_components.elMenuItem, typeof __VLS_components.ElMenuItem, typeof __VLS_components.elMenuItem, ]} */ ;
// @ts-ignore
const __VLS_26 = __VLS_asFunctionalComponent(__VLS_25, new __VLS_25({
    index: "deploy",
    disabled: (!__VLS_ctx.selected),
}));
const __VLS_27 = __VLS_26({
    index: "deploy",
    disabled: (!__VLS_ctx.selected),
}, ...__VLS_functionalComponentArgsRest(__VLS_26));
__VLS_28.slots.default;
(__VLS_ctx.$t('nav.deploy'));
var __VLS_28;
var __VLS_12;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
    ...{ class: "aside-footer" },
});
__VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
(__VLS_ctx.$t('nav.adminToken'));
const __VLS_29 = {}.ElInput;
/** @type {[typeof __VLS_components.ElInput, typeof __VLS_components.elInput, ]} */ ;
// @ts-ignore
const __VLS_30 = __VLS_asFunctionalComponent(__VLS_29, new __VLS_29({
    ...{ 'onChange': {} },
    modelValue: (__VLS_ctx.token),
    type: "password",
    showPassword: true,
    placeholder: (__VLS_ctx.$t('nav.optional')),
}));
const __VLS_31 = __VLS_30({
    ...{ 'onChange': {} },
    modelValue: (__VLS_ctx.token),
    type: "password",
    showPassword: true,
    placeholder: (__VLS_ctx.$t('nav.optional')),
}, ...__VLS_functionalComponentArgsRest(__VLS_30));
let __VLS_33;
let __VLS_34;
let __VLS_35;
const __VLS_36 = {
    onChange: (__VLS_ctx.saveToken)
};
var __VLS_32;
__VLS_asFunctionalElement(__VLS_intrinsicElements.small, __VLS_intrinsicElements.small)({});
(__VLS_ctx.$t('language'));
const __VLS_37 = {}.ElSelect;
/** @type {[typeof __VLS_components.ElSelect, typeof __VLS_components.elSelect, typeof __VLS_components.ElSelect, typeof __VLS_components.elSelect, ]} */ ;
// @ts-ignore
const __VLS_38 = __VLS_asFunctionalComponent(__VLS_37, new __VLS_37({
    ...{ 'onChange': {} },
    modelValue: (__VLS_ctx.locale),
}));
const __VLS_39 = __VLS_38({
    ...{ 'onChange': {} },
    modelValue: (__VLS_ctx.locale),
}, ...__VLS_functionalComponentArgsRest(__VLS_38));
let __VLS_41;
let __VLS_42;
let __VLS_43;
const __VLS_44 = {
    onChange: (__VLS_ctx.changeLocale)
};
__VLS_40.slots.default;
const __VLS_45 = {}.ElOption;
/** @type {[typeof __VLS_components.ElOption, typeof __VLS_components.elOption, ]} */ ;
// @ts-ignore
const __VLS_46 = __VLS_asFunctionalComponent(__VLS_45, new __VLS_45({
    label: "English",
    value: "en",
}));
const __VLS_47 = __VLS_46({
    label: "English",
    value: "en",
}, ...__VLS_functionalComponentArgsRest(__VLS_46));
const __VLS_49 = {}.ElOption;
/** @type {[typeof __VLS_components.ElOption, typeof __VLS_components.elOption, ]} */ ;
// @ts-ignore
const __VLS_50 = __VLS_asFunctionalComponent(__VLS_49, new __VLS_49({
    label: "中文",
    value: "zh",
}));
const __VLS_51 = __VLS_50({
    label: "中文",
    value: "zh",
}, ...__VLS_functionalComponentArgsRest(__VLS_50));
var __VLS_40;
var __VLS_8;
const __VLS_53 = {}.ElContainer;
/** @type {[typeof __VLS_components.ElContainer, typeof __VLS_components.elContainer, typeof __VLS_components.ElContainer, typeof __VLS_components.elContainer, ]} */ ;
// @ts-ignore
const __VLS_54 = __VLS_asFunctionalComponent(__VLS_53, new __VLS_53({}));
const __VLS_55 = __VLS_54({}, ...__VLS_functionalComponentArgsRest(__VLS_54));
__VLS_56.slots.default;
const __VLS_57 = {}.ElHeader;
/** @type {[typeof __VLS_components.ElHeader, typeof __VLS_components.elHeader, typeof __VLS_components.ElHeader, typeof __VLS_components.elHeader, ]} */ ;
// @ts-ignore
const __VLS_58 = __VLS_asFunctionalComponent(__VLS_57, new __VLS_57({}));
const __VLS_59 = __VLS_58({}, ...__VLS_functionalComponentArgsRest(__VLS_58));
__VLS_60.slots.default;
__VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({});
__VLS_asFunctionalElement(__VLS_intrinsicElements.strong, __VLS_intrinsicElements.strong)({});
(__VLS_ctx.active === 'servers' ? __VLS_ctx.$t('server.title') : __VLS_ctx.selected?.ip);
if (__VLS_ctx.selected) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.span, __VLS_intrinsicElements.span)({
        ...{ class: "muted" },
    });
    (__VLS_ctx.selected.username);
    (__VLS_ctx.selected.port);
}
if (__VLS_ctx.selected) {
    __VLS_asFunctionalElement(__VLS_intrinsicElements.div, __VLS_intrinsicElements.div)({
        ...{ class: "actions" },
    });
    const __VLS_61 = {}.ElTag;
    /** @type {[typeof __VLS_components.ElTag, typeof __VLS_components.elTag, typeof __VLS_components.ElTag, typeof __VLS_components.elTag, ]} */ ;
    // @ts-ignore
    const __VLS_62 = __VLS_asFunctionalComponent(__VLS_61, new __VLS_61({
        type: "success",
        effect: "plain",
    }));
    const __VLS_63 = __VLS_62({
        type: "success",
        effect: "plain",
    }, ...__VLS_functionalComponentArgsRest(__VLS_62));
    __VLS_64.slots.default;
    (__VLS_ctx.$t('nav.selected'));
    var __VLS_64;
    const __VLS_65 = {}.ElButton;
    /** @type {[typeof __VLS_components.ElButton, typeof __VLS_components.elButton, typeof __VLS_components.ElButton, typeof __VLS_components.elButton, ]} */ ;
    // @ts-ignore
    const __VLS_66 = __VLS_asFunctionalComponent(__VLS_65, new __VLS_65({
        ...{ 'onClick': {} },
        type: "danger",
        plain: true,
        size: "small",
    }));
    const __VLS_67 = __VLS_66({
        ...{ 'onClick': {} },
        type: "danger",
        plain: true,
        size: "small",
    }, ...__VLS_functionalComponentArgsRest(__VLS_66));
    let __VLS_69;
    let __VLS_70;
    let __VLS_71;
    const __VLS_72 = {
        onClick: (__VLS_ctx.disconnect)
    };
    __VLS_68.slots.default;
    (__VLS_ctx.$t('nav.disconnect'));
    var __VLS_68;
}
var __VLS_60;
const __VLS_73 = {}.ElMain;
/** @type {[typeof __VLS_components.ElMain, typeof __VLS_components.elMain, typeof __VLS_components.ElMain, typeof __VLS_components.elMain, ]} */ ;
// @ts-ignore
const __VLS_74 = __VLS_asFunctionalComponent(__VLS_73, new __VLS_73({}));
const __VLS_75 = __VLS_74({}, ...__VLS_functionalComponentArgsRest(__VLS_74));
__VLS_76.slots.default;
if (__VLS_ctx.active === 'servers') {
    /** @type {[typeof ServerList, ]} */ ;
    // @ts-ignore
    const __VLS_77 = __VLS_asFunctionalComponent(ServerList, new ServerList({
        ...{ 'onSelect': {} },
    }));
    const __VLS_78 = __VLS_77({
        ...{ 'onSelect': {} },
    }, ...__VLS_functionalComponentArgsRest(__VLS_77));
    let __VLS_80;
    let __VLS_81;
    let __VLS_82;
    const __VLS_83 = {
        onSelect: (__VLS_ctx.selectServer)
    };
    var __VLS_79;
}
else if (__VLS_ctx.active === 'nginx' && __VLS_ctx.selected) {
    /** @type {[typeof NginxDashboard, ]} */ ;
    // @ts-ignore
    const __VLS_84 = __VLS_asFunctionalComponent(NginxDashboard, new NginxDashboard({
        ...{ 'onDeploy': {} },
        server: (__VLS_ctx.selected),
        key: (__VLS_ctx.refreshKey),
    }));
    const __VLS_85 = __VLS_84({
        ...{ 'onDeploy': {} },
        server: (__VLS_ctx.selected),
        key: (__VLS_ctx.refreshKey),
    }, ...__VLS_functionalComponentArgsRest(__VLS_84));
    let __VLS_87;
    let __VLS_88;
    let __VLS_89;
    const __VLS_90 = {
        onDeploy: (...[$event]) => {
            if (!!(__VLS_ctx.active === 'servers'))
                return;
            if (!(__VLS_ctx.active === 'nginx' && __VLS_ctx.selected))
                return;
            __VLS_ctx.active = 'deploy';
        }
    };
    var __VLS_86;
}
else if (__VLS_ctx.active === 'deploy' && __VLS_ctx.selected) {
    /** @type {[typeof DeploymentForm, ]} */ ;
    // @ts-ignore
    const __VLS_91 = __VLS_asFunctionalComponent(DeploymentForm, new DeploymentForm({
        ...{ 'onDeployed': {} },
        server: (__VLS_ctx.selected),
    }));
    const __VLS_92 = __VLS_91({
        ...{ 'onDeployed': {} },
        server: (__VLS_ctx.selected),
    }, ...__VLS_functionalComponentArgsRest(__VLS_91));
    let __VLS_94;
    let __VLS_95;
    let __VLS_96;
    const __VLS_97 = {
        onDeployed: (...[$event]) => {
            if (!!(__VLS_ctx.active === 'servers'))
                return;
            if (!!(__VLS_ctx.active === 'nginx' && __VLS_ctx.selected))
                return;
            if (!(__VLS_ctx.active === 'deploy' && __VLS_ctx.selected))
                return;
            __VLS_ctx.refreshKey++;
            __VLS_ctx.active = 'nginx';
        }
    };
    var __VLS_93;
}
var __VLS_76;
var __VLS_56;
var __VLS_3;
/** @type {__VLS_StyleScopedClasses['shell']} */ ;
/** @type {__VLS_StyleScopedClasses['brand']} */ ;
/** @type {__VLS_StyleScopedClasses['brand-mark']} */ ;
/** @type {__VLS_StyleScopedClasses['aside-footer']} */ ;
/** @type {__VLS_StyleScopedClasses['muted']} */ ;
/** @type {__VLS_StyleScopedClasses['actions']} */ ;
var __VLS_dollars;
const __VLS_self = (await import('vue')).defineComponent({
    setup() {
        return {
            ServerList: ServerList,
            NginxDashboard: NginxDashboard,
            DeploymentForm: DeploymentForm,
            selected: selected,
            active: active,
            refreshKey: refreshKey,
            token: token,
            locale: locale,
            selectServer: selectServer,
            saveToken: saveToken,
            changeLocale: changeLocale,
            disconnect: disconnect,
        };
    },
});
export default (await import('vue')).defineComponent({
    setup() {
        return {};
    },
});
; /* PartiallyEnd: #4569/main.vue */
