/**
 * 菜单权限过滤（当前无权限体系，直接放行；后续接入 RBAC 时按用户权限码过滤）。
 * menus: primaryMenus 结构；perms: 用户拥有的权限 id 数组（null/空表示放行全部）。
 */
export function filterMenusByPerm(menus, perms) {
  if (!perms || !perms.length) return menus
  return menus.filter((m) => perms.includes(m.id))
}
