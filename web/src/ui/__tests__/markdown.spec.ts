// markdown.ts — full syntax coverage + XSS-safety vectors (task 6).
// The renderer escapes the ENTIRE source first; every assertion below pins that invariant.
import { describe, it, expect } from 'vitest'
import { renderMarkdown, extractVariables } from '../markdown'

describe('renderMarkdown — syntax branches', () => {
  it('renders plain paragraphs and joins consecutive lines', () => {
    expect(renderMarkdown('hello world')).toBe('<p>hello world</p>')
    expect(renderMarkdown('line one\nline two')).toBe('<p>line one line two</p>')
  })

  it('renders empty / null input as empty string', () => {
    expect(renderMarkdown('')).toBe('')
    expect(renderMarkdown(null as unknown as string)).toBe('')
  })

  it('renders h1..h6 headings and ignores 7+ hashes', () => {
    expect(renderMarkdown('# Title')).toBe('<h1>Title</h1>')
    expect(renderMarkdown('## Sub')).toBe('<h2>Sub</h2>')
    expect(renderMarkdown('### H3')).toBe('<h3>H3</h3>')
    expect(renderMarkdown('#### H4')).toBe('<h4>H4</h4>')
    expect(renderMarkdown('##### H5')).toBe('<h5>H5</h5>')
    expect(renderMarkdown('###### Six')).toBe('<h6>Six</h6>')
    // 7 hashes: not a heading, falls back to paragraph text
    expect(renderMarkdown('####### Seven')).toBe('<p>####### Seven</p>')
  })

  it('renders inline marks: bold, italic, code; code content is protected', () => {
    expect(renderMarkdown('**b** and *i*')).toBe(
      '<p><strong>b</strong> and <em>i</em></p>',
    )
    // inline code parks its content before emphasis rules run
    expect(renderMarkdown('`**not bold**`')).toBe(
      '<p><code class="md-code">**not bold**</code></p>',
    )
    // mid-word asterisks are not emphasis (lookbehind requires non-word char before *)
    expect(renderMarkdown('a*b*c')).toBe('<p>a*b*c</p>')
  })

  it('highlights template variables {{name}} as badges, tolerating inner spaces', () => {
    expect(renderMarkdown('v {{feature_title}} and {{ spaced }}')).toBe(
      '<p>v <code class="badge badge-ghost badge-sm align-middle font-mono">feature_title</code> and ' +
      '<code class="badge badge-ghost badge-sm align-middle font-mono">spaced</code></p>',
    )
  })

  it('renders fenced code blocks, discards the language tag, keeps body raw', () => {
    expect(renderMarkdown('```js\ncode\n```')).toBe('<pre><code>code</code></pre>')
    expect(renderMarkdown('```\n**raw** <b>\n```\nafter')).toBe(
      '<pre><code>**raw** &lt;b&gt;</code></pre>\n<p>after</p>',
    )
  })

  it('renders an unterminated fence to end of input', () => {
    expect(renderMarkdown('```\nabc')).toBe('<pre><code>abc</code></pre>')
  })

  it('passes mermaid fences through as pre.mermaid with escaped source', () => {
    expect(renderMarkdown('```mermaid\ngraph TD; A-->B\n```')).toBe(
      '<pre class="mermaid">graph TD; A--&gt;B</pre>',
    )
    // info string tolerates surrounding whitespace; the keyword itself is case-sensitive
    expect(renderMarkdown('``` mermaid \ngraph TD\n```')).toBe('<pre class="mermaid">graph TD</pre>')
    expect(renderMarkdown('```Mermaid\nx\n```')).toBe('<pre><code>x</code></pre>')
    // diagram markup stays escaped (XSS posture unchanged for the passthrough)
    expect(renderMarkdown('```mermaid\n<b>hi</b>\n```')).toBe(
      '<pre class="mermaid">&lt;b&gt;hi&lt;/b&gt;</pre>',
    )
    // mixed document: mermaid fence + normal fence + prose
    expect(renderMarkdown('intro\n```mermaid\nA-->B\n```\n```js\ncode\n```')).toBe(
      '<p>intro</p>\n<pre class="mermaid">A--&gt;B</pre>\n<pre><code>code</code></pre>',
    )
  })

  it('renders unordered lists with - and * markers', () => {
    expect(renderMarkdown('- a\n- b')).toBe('<ul><li>a</li><li>b</li></ul>')
    expect(renderMarkdown('* a')).toBe('<ul><li>a</li></ul>')
  })

  it('renders ordered lists with "1." and "1)" markers', () => {
    expect(renderMarkdown('1. a\n2. b')).toBe('<ol><li>a</li><li>b</li></ol>')
    expect(renderMarkdown('1) a')).toBe('<ol><li>a</li></ol>')
  })

  it('splits list types and closes lists at paragraph boundaries', () => {
    expect(renderMarkdown('1. x\n- y')).toBe('<ol><li>x</li></ol>\n<ul><li>y</li></ul>')
    expect(renderMarkdown('intro:\n- a')).toBe('<p>intro:</p>\n<ul><li>a</li></ul>')
    expect(renderMarkdown('- a\noutro')).toBe('<ul><li>a</li></ul>\n<p>outro</p>')
  })

  it('links only http(s) targets, with safe rel attributes', () => {
    expect(renderMarkdown('[text](http://a.b/c)')).toBe(
      '<p><a href="http://a.b/c" target="_blank" rel="noopener noreferrer">text</a></p>',
    )
    expect(renderMarkdown('[t](https://a.b/c)')).toContain('href="https://a.b/c"')
    // already-escaped ampersand stays a valid href
    expect(renderMarkdown('[t](https://a.b/?x=1&y=2)')).toContain(
      'href="https://a.b/?x=1&amp;y=2"',
    )
  })
})

describe('renderMarkdown — XSS vectors', () => {
  it('neutralizes <script> injection', () => {
    const out = renderMarkdown('<script>alert(1)</script>')
    expect(out).toBe('<p>&lt;script&gt;alert(1)&lt;/script&gt;</p>')
    expect(out).not.toContain('<script')
  })

  it('neutralizes quote/attr breakout "><img onerror=…>', () => {
    const out = renderMarkdown('"><img src=x onerror=alert(1)>')
    expect(out).toBe('<p>&quot;&gt;&lt;img src=x onerror=alert(1)&gt;</p>')
    expect(out).not.toContain('<img')
    expect(out).not.toContain('"><')
  })

  it('refuses javascript: URLs in link syntax', () => {
    const out = renderMarkdown('[x](javascript:alert(1))')
    expect(out).not.toContain('<a ')
    expect(out).not.toContain('href=')
    expect(out).toContain('[x](javascript:alert(1))') // stays inert literal text
  })

  it('escapes markup inside fenced code blocks', () => {
    const out = renderMarkdown('```\n<script>alert(1)</script>\n```')
    expect(out).toBe('<pre><code>&lt;script&gt;alert(1)&lt;/script&gt;</code></pre>')
  })

  it('backtick fence breakout attempt collapses into an escaped block', () => {
    // an inline ``` swallows the rest of its line as the fence header and the
    // remainder of input becomes the (escaped) code body — no raw markup can survive
    const out = renderMarkdown('go ``` <script>alert(1)</script> ``` end\nplain')
    expect(out).toBe('<p>go <pre><code>plain</code></pre></p>')
    expect(out).not.toContain('<script')
  })

  it('escapes event-handler payloads in link text', () => {
    const out = renderMarkdown('[<img src=x onerror=alert(1)>](https://a.b)')
    expect(out).not.toContain('<img')
    expect(out).toContain('&lt;img src=x onerror=alert(1)&gt;')
  })
})

describe('extractVariables', () => {
  it('returns unique names in first-seen order', () => {
    expect(extractVariables('{{foo}} {{bar}} {{foo}}')).toEqual(['foo', 'bar'])
  })

  it('tolerates inner spaces', () => {
    expect(extractVariables('{{ spaced }}')).toEqual(['spaced'])
  })

  it('rejects invalid identifiers', () => {
    expect(extractVariables('{{9bad}}')).toEqual([])
    expect(extractVariables('{{a-b}}')).toEqual([])
    expect(extractVariables('{} { } {{}}')).toEqual([])
  })

  it('handles empty and null input', () => {
    expect(extractVariables('')).toEqual([])
    expect(extractVariables(null as unknown as string)).toEqual([])
  })
})
