import type { TokenItem, TokenReport, Rotation } from '../api/client'
import { invoke, type Result } from '../api'

const root = document.querySelector<HTMLElement>('#app')!
const state = {
  version: '',
  file: '',
  items: [] as TokenItem[],
  auto: null as Rotation | null,
  selectedIdx: 0,
  token: '',
  noVerify: false,
  doctor: null as Result<'doctor'> | null,
  glab: null as Result<'glabStatus'> | null,
  glabHost: '',
  glabToken: '',
  glabNotice: null as NoticeValue | null,
  busy: '',
  notice: null as NoticeValue | null,
  nextAutoCheck: 0,
}

const { el, badge, notice } = window.credentialUI

function statusOf(rep: TokenReport) {
  if (rep.revoked || rep.expired || rep.valid === false)
    return ['err', rep.revoked ? '已吊销' : rep.expired ? '已过期' : '无效']
  if (rep.valid === true) return ['ok', '有效']
  return ['warn', '未知']
}

function render() {
  const busy = !!state.busy
  const selected = state.items[state.selectedIdx] || null
  const badCount = state.items.filter(
    (it) => it.report.expired || it.report.revoked || it.report.valid === false,
  ).length

  const view = el(
    'div',
    null,
    el(
      'header',
      { class: 'head' },
      el(
        'div',
        { class: 'head-title' },
        el('h1', null, 'npm Token'),
        state.version ? el('span', { class: 'version' }, 'v' + state.version) : null,
        el(
          'span',
          { class: 'badge ' + (badCount ? 'err' : state.items.length ? 'ok' : '') },
          el('span', { class: 'dot' }),
          badCount ? `${badCount} 组异常` : `${state.items.length} 组 Token`,
        ),
      ),
      el(
        'div',
        { class: 'actions' },
        el(
          'button',
          { disabled: busy, onClick: toggleAuto },
          state.auto?.enabled ? `面板自动换新：开（${state.auto.ifDays} 天）` : '自动换新：关',
        ),
        el('button', { disabled: busy, onClick: runDoctor }, state.busy === 'doctor' ? '诊断中…' : '只读诊断'),
        el('button', { disabled: busy, onClick: load }, state.busy === 'load' ? '检查中…' : '刷新检查'),
      ),
    ),
    notice(state.notice),
    state.file ? el('p', { class: 'muted mono', style: 'margin:0 0 10px' }, '配置文件：' + state.file) : null,
    el(
      'section',
      { class: 'card' },
      el('h2', null, '.npmrc Token 分组'),
      state.items.length === 0
        ? el(
            'p',
            { class: 'muted' },
            state.busy === 'load' ? '正在读取并检查 .npmrc…' : '未发现 registry token 条目。',
          )
        : el(
            'div',
            { class: 'list' },
            state.items.map((it, idx) => {
              const rep = it.report
              const [cls, label] = statusOf(rep)
              return el(
                'button',
                {
                  type: 'button',
                  class: 'item' + (idx === state.selectedIdx ? ' selected' : ''),
                  onClick: () => {
                    state.selectedIdx = idx
                    render()
                  },
                },
                el(
                  'div',
                  { class: 'item-main' },
                  el(
                    'div',
                    { class: 'item-title' },
                    el('span', { class: 'mono' }, (rep.hosts || []).join(', ') || 'registry'),
                    el('span', { class: 'badge' }, rep.kind || 'unknown'),
                    el('span', { class: 'badge' }, `${(rep.entries || []).length} 条`),
                  ),
                  el(
                    'div',
                    { class: 'item-sub mono' },
                    [
                      rep.token || '',
                      rep.expires_in ? '到期 ' + rep.expires_in : rep.expires_at ? '到期 ' + rep.expires_at : '',
                    ]
                      .filter(Boolean)
                      .join(' · '),
                  ),
                ),
                badge(cls, label),
              )
            }),
          ),
    ),
    selected
      ? el(
          'section',
          { class: 'card' },
          el('h2', null, '更新 Token · ' + ((selected.report.hosts || []).join(', ') || 'registry')),
          el(
            'div',
            null,
            el(
              'div',
              { class: 'field' },
              el('label', { for: 'token' }, '新 Token（不会回显，写入前自动备份）'),
              el('input', {
                id: 'token',
                class: 'input mono',
                type: 'password',
                autocomplete: 'off',
                placeholder: '粘贴新的 registry token',
                value: state.token,
                disabled: busy,
                onInput: (e) => {
                  state.token = e.target.value
                },
                onKeydown: (e) => {
                  if (e.key === 'Enter') onSubmit(e, selected)
                },
              }),
            ),
            el(
              'div',
              { class: 'row' },
              el(
                'label',
                { class: 'check' },
                el('input', {
                  type: 'checkbox',
                  checked: state.noVerify,
                  disabled: busy,
                  onChange: (e) => {
                    state.noVerify = e.target.checked
                  },
                }),
                '跳过联网复验',
              ),
            ),
            el(
              'div',
              { class: 'actions' },
              el(
                'button',
                { type: 'button', class: 'primary', disabled: busy, onClick: (e) => onSubmit(e, selected) },
                state.busy === 'set' ? '写入中…' : '更新 Token',
              ),
            ),
          ),
        )
      : null,
    state.doctor
      ? el(
          'section',
          { class: 'card' },
          el('h2', null, '只读诊断报告'),
          el('pre', { class: 'diag' }, JSON.stringify(state.doctor, null, 2)),
        )
      : null,
    el(
      'section',
      { class: 'card' },
      el(
        'div',
        { class: 'head', style: 'margin-bottom:8px' },
        el(
          'div',
          { class: 'head-title' },
          el('h2', { style: 'margin:0' }, 'GitLab CLI 登录（glab）'),
          state.glab?.cliFound
            ? el('span', { class: 'badge ok' }, '官方 glab CLI')
            : el('span', { class: 'badge warn' }, '未检测到 glab CLI'),
        ),
        el(
          'button',
          { type: 'button', disabled: busy, onClick: loadGlab },
          state.busy === 'glab' ? '刷新中…' : '刷新 glab',
        ),
      ),
      notice(state.glabNotice, 'margin-bottom:10px'),
      state.glab?.hosts?.length
        ? el(
            'div',
            { class: 'list', style: 'margin-bottom:12px' },
            state.glab.hosts.map((h) => {
              const ok = h.status === 'authenticated'
              const cls = ok ? 'ok' : h.status === 'signed_out' ? 'warn' : 'err'
              const label = ok ? '已登录' : h.status === 'signed_out' ? '未登录' : '检查失败'
              const sub = [h.user, h.source, ok ? (h.expiresAt ? '到期 ' + h.expiresAt : '到期时间未知') : '']
                .filter(Boolean)
                .join(' · ')
              return el(
                'div',
                { class: 'item', style: 'cursor:default' },
                el(
                  'div',
                  { class: 'item-main' },
                  el('div', { class: 'item-title' }, el('span', { class: 'mono' }, h.host), badge(cls, label)),
                  sub ? el('div', { class: 'item-sub mono' }, sub) : null,
                ),
                el(
                  'button',
                  { type: 'button', disabled: busy, onClick: () => onGlabLogout(h.host) },
                  '删除 / 退出',
                ),
              )
            }),
          )
        : el(
            'p',
            { class: 'muted', style: 'margin:0 0 12px' },
            state.glab?.cliFound
              ? '本机 glab 暂无已记录的主机。'
              : '未检测到官方 glab CLI，可运行 winget install glab.glab 安装。',
          ),
      state.glab?.cliFound
        ? el(
            'div',
            { class: 'row', style: 'margin:0' },
            el('input', {
              class: 'input mono',
              style: 'flex:1;min-width:160px',
              type: 'text',
              placeholder: 'gitlab.example.com',
              value: state.glabHost,
              disabled: busy,
              onInput: (e) => {
                state.glabHost = e.target.value
              },
            }),
            el('input', {
              class: 'input mono',
              style: 'flex:1.2;min-width:180px',
              type: 'password',
              autocomplete: 'off',
              placeholder: 'PAT（仅通过 stdin 传给 glab CLI）',
              value: state.glabToken,
              disabled: busy,
              onInput: (e) => {
                state.glabToken = e.target.value
              },
              onKeydown: (e) => {
                if (e.key === 'Enter') onGlabLogin()
              },
            }),
            el(
              'button',
              { type: 'button', class: 'primary', disabled: busy, onClick: onGlabLogin },
              state.busy === 'glabLogin' ? '登录中…' : '登录 glab',
            ),
          )
        : null,
    ),
  )
  root.replaceChildren(view)
}

function setNotice(kind: string, text: string) {
  state.notice = { kind, text }
  render()
}

async function loadGlab() {
  try {
    state.glab = await invoke('glabStatus')
  } catch (e) {
    state.glabNotice = { kind: 'err', text: '读取 glab 状态失败：' + (e instanceof Error ? e.message : e) }
  }
  render()
}

async function onGlabLogin() {
  const host = state.glabHost.trim()
  const token = state.glabToken.trim()
  if (!host) return ((state.glabNotice = { kind: 'warn', text: '请填写 GitLab 主机名' }), render())
  if (!token) return ((state.glabNotice = { kind: 'warn', text: '请粘贴 GitLab PAT' }), render())
  state.busy = 'glabLogin'
  state.glabNotice = { kind: 'warn', text: '正在通过官方 glab CLI 登录 ' + host + ' …' }
  render()
  try {
    await invoke('glabLogin', { host, token })
    state.glabToken = ''
    await loadGlab()
    state.glabNotice = { kind: 'ok', text: '已登录 glab：' + host }
  } catch (err) {
    state.glabNotice = { kind: 'err', text: 'glab 登录失败：' + (err instanceof Error ? err.message : err) }
  } finally {
    state.busy = ''
    render()
  }
}

async function onGlabLogout(host: string) {
  if (!window.confirm('确定通过官方 glab auth logout 删除 ' + host + ' 的登录凭据与配置？')) return
  state.busy = 'glabLogout'
  state.glabNotice = { kind: 'warn', text: '正在删除 ' + host + ' …' }
  render()
  try {
    await invoke('glabLogout', { host })
    await loadGlab()
    state.glabNotice = { kind: 'ok', text: '已移除 glab 主机：' + host }
  } catch (err) {
    state.glabNotice = { kind: 'err', text: '删除失败：' + (err instanceof Error ? err.message : err) }
  } finally {
    state.busy = ''
    render()
  }
}

async function load() {
  state.busy = 'load'
  render()
  try {
    const r = await invoke('check')
    state.version = r.version || ''
    state.file = r.file || ''
    state.items = r.items || []
    state.auto = r.auto || null
    if (state.selectedIdx >= state.items.length) state.selectedIdx = 0
    await loadGlab()
  } catch (e) {
    setNotice('err', '检查失败：' + (e instanceof Error ? e.message : e))
    return
  } finally {
    state.busy = ''
    render()
  }
}

async function onSubmit(e: Event, item: TokenItem) {
  e?.preventDefault?.()
  if (!state.token.trim()) return setNotice('warn', '请粘贴新的 token')
  state.busy = 'set'
  state.notice = null
  render()
  try {
    const hosts = item.report.hosts || []
    const r = await invoke('setToken', {
      host: hosts[0] || '',
      token: state.token,
      noVerify: state.noVerify,
    })
    state.token = ''
    await load()
    setNotice('ok', '已更新 ' + (hosts[0] || 'token') + (r.tokenMasked ? '：' + r.tokenMasked : ''))
  } catch (err) {
    setNotice('err', '更新失败：' + (err instanceof Error ? err.message : err))
  } finally {
    state.busy = ''
    render()
  }
}

async function toggleAuto() {
  const next = !state.auto?.enabled
  state.busy = 'auto'
  render()
  try {
    const r = await invoke('auto', { enabled: next, ifDays: state.auto?.ifDays || 30 })
    state.auto = r
    state.nextAutoCheck = 0
    setNotice('ok', next ? `已开启自动换新（到期前 ${r.ifDays} 天）` : '已关闭自动换新')
  } catch (err) {
    setNotice('err', '切换自动换新失败：' + (err instanceof Error ? err.message : err))
  } finally {
    state.busy = ''
    render()
  }
}

async function maybeAutoRotate() {
  if (state.busy || !state.auto?.enabled || document.hidden || Date.now() < state.nextAutoCheck) return
  state.nextAutoCheck = Date.now() + 15 * 60 * 1000
  state.busy = 'autoRefresh'
  render()
  try {
    const result = await invoke('autoRefresh')
    if (result.rotated) await load()
    if (result.failed)
      setNotice(
        'warn',
        '自动换新成功 ' + result.rotated + ' 组，失败 ' + result.failed + ' 组。请检查 GitLab 登录与 .npmrc。',
      )
    else if (result.rotated) setNotice('ok', '已自动换新 ' + result.rotated + ' 组 GitLab 凭据')
  } catch (err) {
    setNotice('err', '自动换新失败：' + (err instanceof Error ? err.message : err))
  } finally {
    state.busy = ''
    render()
  }
}

async function runDoctor() {
  state.busy = 'doctor'
  state.notice = null
  render()
  try {
    state.doctor = await invoke('doctor')
    setNotice('ok', '诊断完成')
  } catch (err) {
    setNotice('err', '诊断失败：' + (err instanceof Error ? err.message : err))
  } finally {
    state.busy = ''
    render()
  }
}

load().then(maybeAutoRotate)
setInterval(() => void maybeAutoRotate(), 60000)
