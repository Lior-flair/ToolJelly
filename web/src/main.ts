import { createApp } from 'vue'
import {
  AutoComplete,
  Alert,
  Button,
  Checkbox,
  Spin,
  Switch,
  Collapse,
  ConfigProvider,
  Drawer,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Popover,
  Progress,
  Select,
  Radio,
  Skeleton,
  Steps,
  Tabs,
  Tooltip,
} from 'ant-design-vue'
import 'ant-design-vue/dist/reset.css'
import './style.css'
import App from './App.vue'
import './workspace.css'
import './glass.css'
import './resources.css'
import './phase3.css'

const app = createApp(App)

;[
  AutoComplete,
  Alert,
  Button,
  Checkbox,
  Spin,
  Switch,
  Collapse,
  ConfigProvider,
  Drawer,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Popover,
  Progress,
  Select,
  Radio,
  Skeleton,
  Steps,
  Tabs,
  Tooltip,
].forEach(component => app.use(component))

app.mount('#app')
