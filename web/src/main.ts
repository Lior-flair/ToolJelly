import { createApp } from 'vue'
import {
  Alert,
  Button,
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

const app = createApp(App)

;[
  Alert,
  Button,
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
