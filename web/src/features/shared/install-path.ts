// Erlang, the MSYS build of Redis and the chroot database bundles all mishandle
// non-ASCII characters and spaces in paths, so the rules the backend enforces
// are mirrored here to give immediate feedback. The backend still validates on
// submit.
const CJK = /[\u2E80-\u9FFF\uF900-\uFAFF\uFE30-\uFE4F\uFF00-\uFFEF]/
// eslint-disable-next-line no-control-regex
const NON_ASCII = /[^\x00-\x7F]/
const WHITESPACE = /[ \t]/

/** react-hook-form 校验函数：合法返回 true，否则返回错误文案 */
export function validateInstallPath(value: string, label = '安装路径') {
  const path = value.trim()
  if (!path) return true
  if (CJK.test(path)) return `${label}不能包含中文`
  if (NON_ASCII.test(path)) return `${label}只能包含 ASCII 字符`
  if (WHITESPACE.test(path)) return `${label}不能包含空格`
  return true
}
