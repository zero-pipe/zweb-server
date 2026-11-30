import Vue from 'vue'
import VueRouter from 'vue-router'
import store from '@/store'
import Layout from '@/layout'
import Login from '@/views/Login.vue'
import PlaceholderPage from '@/views/PlaceholderPage.vue'
import Dashboard from '@/views/dashboard/index.vue'
import { primaryMenus } from '@/layout/menu'

Vue.use(VueRouter)

// 已实现页面组件映射（按 path）。未列出的菜单项 → PlaceholderPage。
const implemented = {
  '/dashboard': Dashboard
}

// 由菜单规范自动生成业务子路由（二级菜单项 = 一个页面）。
function buildMenuRoutes() {
  const routes = []
  primaryMenus.forEach((primary) => {
    (primary.children || []).forEach((child) => {
      const component = implemented[child.path] || PlaceholderPage
      routes.push({
        path: child.path.replace(/^\//, ''),
        name: child.path.replace(/[^a-zA-Z0-9]/g, '_'),
        component,
        meta: { title: child.title, group: primary.title }
      })
    })
  })
  return routes
}

const routes = [
  { path: '/login', name: 'Login', component: Login, meta: { public: true, title: '登录' } },
  {
    // 刷新页签用的空跳板
    path: '/redirect/:path(.*)',
    component: Layout,
    hidden: true,
    children: [
      {
        path: '',
        component: {
          beforeCreate() {
            const { params, query } = this.$route
            const path = params.path
            this.$router.replace({ path: '/' + path, query })
          },
          render: (h) => h()
        }
      }
    ]
  },
  {
    path: '/',
    component: Layout,
    redirect: '/dashboard',
    children: buildMenuRoutes()
  },
  { path: '*', redirect: '/dashboard' }
]

const router = new VueRouter({
  mode: 'history',
  routes
})

router.beforeEach((to, from, next) => {
  const isLogin = store.getters.isLogin
  if (to.meta.public) {
    if (to.path === '/login' && isLogin) return next('/dashboard')
    return next()
  }
  if (!isLogin) {
    return next({ path: '/login', query: { redirect: to.fullPath } })
  }
  next()
})

export default router
