import { css } from '@codemirror/lang-css'
import { html } from '@codemirror/lang-html'
import { javascript } from '@codemirror/lang-javascript'
import { json } from '@codemirror/lang-json'
import { xml } from '@codemirror/lang-xml'
import { yaml } from '@codemirror/lang-yaml'
import { StreamLanguage, type LanguageSupport, type StreamParser } from '@codemirror/language'
import { nginx } from '@codemirror/legacy-modes/mode/nginx'
import { properties } from '@codemirror/legacy-modes/mode/properties'
import { shell } from '@codemirror/legacy-modes/mode/shell'
import { oneDark } from '@codemirror/theme-one-dark'
import { EditorView } from '@codemirror/view'
import CodeMirror from '@uiw/react-codemirror'
import type { Extension } from '@codemirror/state'

const legacy = <State,>(parser: StreamParser<State>): Extension => StreamLanguage.define(parser)

const languageExtension = (language: string): Extension | LanguageSupport | undefined => {
  switch (language) {
    case 'javascript': return javascript()
    case 'css': return css()
    case 'html': return html()
    case 'json': return json()
    case 'yaml': return yaml()
    case 'xml': return xml()
    case 'ini': return legacy(properties)
    case 'shell': return legacy(shell)
    case 'nginx': return legacy(nginx)
    default: return undefined
  }
}

/** 站点内置的轻量代码编辑器（CodeMirror），所有资源随前端打包，不依赖外部 CDN。 */
export function CodeEditor({
  value,
  onChange,
  language = 'plaintext',
  height = '65vh',
  readOnly = false,
  fontSize,
}: {
  value?: string
  onChange?: (value: string) => void
  /** javascript | css | html | json | yaml | xml | ini | shell | nginx，其余按纯文本处理 */
  language?: string
  height?: string
  readOnly?: boolean
  fontSize?: number
}) {
  const extensions: Extension[] = [EditorView.lineWrapping]
  const lang = languageExtension(language)
  if (lang) extensions.push(lang)
  if (fontSize) extensions.push(EditorView.theme({ '&': { fontSize: `${fontSize}px` } }))
  return (
    <CodeMirror
      value={value ?? ''}
      height={height}
      theme={oneDark}
      readOnly={readOnly}
      editable={!readOnly}
      extensions={extensions}
      onChange={onChange}
      basicSetup={{ foldGutter: false }}
    />
  )
}
