import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import i18n from './i18n/index.js'
import './style.css'

const router = createRouter({
  history: createWebHistory(),
  scrollBehavior(to, from, saved) {
    if (saved) return saved
    if (to.path !== from.path) return { top: 0 }
  },
  routes: [
    { path: '/', component: () => import('./views/QuickStart.vue') },
    { path: '/usage', component: () => import('./views/Dashboard.vue') },
    { path: '/keys', component: () => import('./views/ApiKeys.vue') },
    { path: '/providers', component: () => import('./views/Providers.vue') },
    { path: '/combos', component: () => import('./views/Combos.vue') },
    { path: '/tunnel', component: () => import('./views/Tunnel.vue') },
    { path: '/client', component: () => import('./views/Client.vue') },
    { path: '/logs', component: () => import('./views/Logs.vue') },
    { path: '/settings', component: () => import('./views/Settings.vue') },
    { path: '/accounts', component: () => import('./views/AccountUsage.vue') },
    { path: '/about', component: () => import('./views/About.vue') },
  ],
})

createApp(App).use(i18n).use(router).mount('#app')
