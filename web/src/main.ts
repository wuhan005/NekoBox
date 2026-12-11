import {createApp} from 'vue'
import App from './App.vue'
import './style.less'
import store from './store'
import router from './router'
import {applyLocale, currentLocale, i18n} from './i18n'
import {setupLocale} from './utils/locale'
import {setupTheme} from './utils/theme'
import 'vue3-toastify/dist/index.css'

import UIkit from 'uikit'
import Icons from 'uikit/dist/js/uikit-icons'
import '../node_modules/uikit/dist/js/uikit-icons.min.js'

import 'vue-loading-skeleton/dist/style.css'

UIkit.use(Icons)

applyLocale(currentLocale())
    .catch(() => applyLocale('zh-CN'))
    .then(() => {
        const app = createApp(App)
        app.use(store)
        app.use(i18n)
        app.use(router)
        setupTheme()
        setupLocale()
        app.mount('#app')
    })
