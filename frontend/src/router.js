import { createRouter, createWebHistory } from 'vue-router'

const routes = [
  {
    path: '/',
    redirect: '/sql',
  },
  {
    path: '/sql',
    name: 'SQLConsole',
    component: () => import('./components/SQLConsole.vue'),
  },
  {
    path: '/tables',
    name: 'Tables',
    component: () => import('./components/TableList.vue'),
  },
  {
    path: '/table/:name',
    name: 'TableData',
    component: () => import('./components/DataTable.vue'),
  },
  {
    path: '/sync',
    name: 'SyncStatus',
    component: () => import('./components/SyncStatus.vue'),
  },
  {
    path: '/merkle',
    name: 'MerkleStatus',
    component: () => import('./components/MerkleStatus.vue'),
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

export default router
