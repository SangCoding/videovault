import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { ensureSession } from './session'

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'browse',
    component: () => import('./views/BrowseView.vue'),
  },
  {
    path: '/tags',
    name: 'tags',
    component: () => import('./views/TagsView.vue'),
  },
  {
    path: '/play/:id',
    name: 'play',
    component: () => import('./views/PlayerView.vue'),
  },
  {
    path: '/login',
    name: 'login',
    component: () => import('./views/LoginView.vue'),
    meta: { public: true },
  },
  {
    path: '/settings',
    name: 'settings',
    component: () => import('./views/SettingsView.vue'),
  },
  {
    path: '/:pathMatch(.*)*',
    redirect: '/',
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach(async (to) => {
  const logged = await ensureSession()
  if (!logged && !to.meta.public) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  if (logged && to.name === 'login') {
    return { path: '/' }
  }
  return true
})

export default router
