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
  Popover,
  Progress,
  Skeleton,
  Steps,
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
  Popover,
  Progress,
  Skeleton,
  Steps,
].forEach(component => app.use(component))

app.mount('#app')
