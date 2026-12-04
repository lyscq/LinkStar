import { useCallback, useEffect, useRef, useState } from 'react'
import {
  Bell,
  CheckCircle2,
  Mail,
  MessageSquare,
  Save,
  Send,
  ShieldAlert,
} from 'lucide-react'
import { Card, CardHeader } from '../components/Card'
import * as api from '../lib/api'
import type {
  NotifyChannel,
  NotifyConfigView,
  NotifySavePayload,
} from '../types'

const fieldCls =
  'w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none transition focus:border-blue-400'
const labelCls = 'mb-1 block text-xs font-semibold text-slate-500'
const hintCls = 'mt-1 text-[11px] leading-relaxed text-slate-400'

// 默认消息模板，和后端 DefaultMessage 保持一致（后端为空时会兜底，这里给出可见默认值）
const DEFAULT_MESSAGE =
  '【LinkStar】服务 #{service_name} 地址已更新\n公网地址：#{address}\n协议：#{protocol}　内网端口：#{internal_port}\n时间：#{updated_at}'

interface Toast {
  id: number
  text: string
}

function useToast() {
  const [toasts, setToasts] = useState<Toast[]>([])
  const idRef = useRef(0)
  const show = useCallback((text: string) => {
    const id = ++idRef.current
    setToasts((p) => [...p, { id, text }])
    window.setTimeout(() => setToasts((p) => p.filter((t) => t.id !== id)), 2600)
  }, [])
  return { toasts, show }
}

function emptyForm(): NotifySavePayload {
  return {
    wecom: { enabled: false, webhook: '' },
    dingtalk: { enabled: false, webhook: '', secret: '' },
    email: {
      enabled: false,
      smtpHost: '',
      smtpPort: 465,
      username: '',
      password: '',
      from: '',
      to: '',
      useTLS: true,
    },
    message: DEFAULT_MESSAGE,
  }
}

// 后端视图不回密钥明文，用 hasSecret / hasPass 标记提示用户「已配置」
function viewToForm(v: NotifyConfigView): NotifySavePayload {
  return {
    wecom: {
      enabled: v.wecom.enabled,
      webhook: v.wecom.webhook || '',
    },
    dingtalk: {
      enabled: v.dingtalk.enabled,
      webhook: v.dingtalk.webhook || '',
      secret: '', // 留空 = 沿用旧值
    },
    email: {
      enabled: v.email.enabled,
      smtpHost: v.email.smtpHost || '',
      smtpPort: v.email.smtpPort || 465,
      username: v.email.username || '',
      password: '', // 留空 = 沿用旧值
      from: v.email.from || '',
      to: v.email.to || '',
      useTLS: !!v.email.useTLS,
    },
    message: v.message || DEFAULT_MESSAGE,
  }
}

/** 渠道卡片上的开关 */
function EnableToggle({
  enabled,
  onChange,
  enabledLabel = '已启用',
  disabledLabel = '未启用',
}: {
  enabled: boolean
  onChange: (v: boolean) => void
  enabledLabel?: string
  disabledLabel?: string
}) {
  return (
    <button
      type="button"
      onClick={() => onChange(!enabled)}
      className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold transition ${
        enabled
          ? 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200'
          : 'bg-slate-100 text-slate-500 ring-1 ring-slate-200'
      }`}
    >
      <span className={`h-1.5 w-1.5 rounded-full ${enabled ? 'bg-emerald-500' : 'bg-slate-400'}`} />
      {enabled ? enabledLabel : disabledLabel}
    </button>
  )
}

/** 渠道卡片外壳 */
function ChannelCard({
  icon: Icon,
  title,
  subtitle,
  enabled,
  onToggle,
  children,
  accent,
}: {
  icon: typeof Bell
  title: string
  subtitle: string
  enabled: boolean
  onToggle: (v: boolean) => void
  children: React.ReactNode
  accent: string
}) {
  return (
    <Card className={enabled ? '' : 'opacity-80'}>
      <CardHeader
        title={
          <span className="flex items-center gap-2">
            <span className={`grid h-7 w-7 place-items-center rounded-lg ${accent}`}>
              <Icon className="h-4 w-4" />
            </span>
            <span>{title}</span>
          </span>
        }
        action={<EnableToggle enabled={enabled} onChange={onToggle} />}
      />
      <p className="mb-3 text-xs text-slate-500">{subtitle}</p>
      <div className={enabled ? 'space-y-3' : 'pointer-events-none space-y-3 opacity-60'}>{children}</div>
    </Card>
  )
}

export function Notify() {
  const [form, setForm] = useState<NotifySavePayload>(emptyForm)
  const [view, setView] = useState<NotifyConfigView | null>(null)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState<NotifyChannel | null>(null)
  const [err, setErr] = useState('')
  const { toasts, show: toast } = useToast()

  const load = useCallback(async () => {
    try {
      const v = await api.getNotifyConfig()
      setForm(viewToForm(v))
      setView(v)
      setErr('')
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const save = async () => {
    setSaving(true)
    setErr('')
    try {
      const v = await api.saveNotifyConfig(form)
      setForm(viewToForm(v))
      setView(v)
      toast('通知设置已保存')
    } catch (e) {
      setErr(e instanceof Error ? e.message : '保存失败')
      toast('保存失败: ' + (e instanceof Error ? e.message : ''))
    } finally {
      setSaving(false)
    }
  }

  const test = async (channel: NotifyChannel) => {
    setTesting(channel)
    try {
      await api.testNotify(channel)
      toast('测试通知已发送，请到对应渠道查看')
    } catch (e) {
      toast('测试失败: ' + (e instanceof Error ? e.message : ''))
    } finally {
      setTesting(null)
    }
  }

  if (loading) {
    return <div className="rounded-2xl bg-white p-8 text-center text-sm text-slate-400">加载通知设置…</div>
  }

  return (
    <div className="space-y-4">
      <div>
        <h1 className="flex items-center gap-2 text-lg font-bold text-slate-800">
          <Bell className="h-5 w-5 text-blue-500" />
          通知设置
        </h1>
        <p className="mt-1 text-xs text-slate-500">
          洞的公网地址发生变化时，把新地址推送到下列渠道。各渠道独立开关，配置好可以先点「发送测试」验证。
        </p>
      </div>

      {err && (
        <div className="flex items-start gap-2 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-xs text-rose-700">
          <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" />
          <span className="min-w-0 break-all">{err}</span>
        </div>
      )}

      {/* 企业微信 */}
      <ChannelCard
        icon={MessageSquare}
        title="企业微信通知"
        subtitle="在企业微信群里添加「群机器人」，复制它的 Webhook 地址粘到下面。地址形如 https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=xxx"
        enabled={form.wecom.enabled}
        onToggle={(v) => setForm({ ...form, wecom: { ...form.wecom, enabled: v } })}
        accent="bg-blue-50 text-blue-600"
      >
        <div>
          <label className={labelCls}>机器人 Webhook 地址</label>
          <input
            className={fieldCls}
            value={form.wecom.webhook}
            onChange={(e) => setForm({ ...form, wecom: { ...form.wecom, webhook: e.target.value } })}
            placeholder="https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..."
          />
        </div>
        <TestButton channel="wecom" testing={testing} onClick={test} />
      </ChannelCard>

      {/* 钉钉 */}
      <ChannelCard
        icon={MessageSquare}
        title="钉钉通知"
        subtitle="在钉钉群里添加「自定义机器人」，复制 Webhook 地址。若设置了加签安全验证，把密钥一并填上。"
        enabled={form.dingtalk.enabled}
        onToggle={(v) => setForm({ ...form, dingtalk: { ...form.dingtalk, enabled: v } })}
        accent="bg-indigo-50 text-indigo-600"
      >
        <div>
          <label className={labelCls}>机器人 Webhook 地址</label>
          <input
            className={fieldCls}
            value={form.dingtalk.webhook}
            onChange={(e) => setForm({ ...form, dingtalk: { ...form.dingtalk, webhook: e.target.value } })}
            placeholder="https://oapi.dingtalk.com/robot/send?access_token=..."
          />
        </div>
        <div>
          <label className={labelCls}>
            加签密钥（可选）
            {view?.dingtalk.hasSecret && (
              <span className="ml-2 font-normal text-emerald-600">已配置，留空表示不修改</span>
            )}
          </label>
          <input
            type="password"
            className={fieldCls}
            value={form.dingtalk.secret}
            onChange={(e) => setForm({ ...form, dingtalk: { ...form.dingtalk, secret: e.target.value } })}
            placeholder={view?.dingtalk.hasSecret ? '••••••••（留空沿用）' : 'SEC 开头的加签密钥'}
          />
          <div className={hintCls}>没开启加签就留空；开启了却填错，测试会返回签名错误。</div>
        </div>
        <TestButton channel="dingtalk" testing={testing} onClick={test} />
      </ChannelCard>

      {/* 邮件 */}
      <ChannelCard
        icon={Mail}
        title="邮件通知"
        subtitle="通过 SMTP 发邮件。多个收件人用分号或逗号分隔。465 端口选 SSL/TLS，587 端口会自动 STARTTLS。"
        enabled={form.email.enabled}
        onToggle={(v) => setForm({ ...form, email: { ...form.email, enabled: v } })}
        accent="bg-amber-50 text-amber-600"
      >
        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className={labelCls}>SMTP 服务器</label>
            <input
              className={fieldCls}
              value={form.email.smtpHost}
              onChange={(e) => setForm({ ...form, email: { ...form.email, smtpHost: e.target.value } })}
              placeholder="smtp.example.com"
            />
          </div>
          <div>
            <label className={labelCls}>端口</label>
            <input
              type="number"
              className={fieldCls}
              value={form.email.smtpPort}
              onChange={(e) => setForm({ ...form, email: { ...form.email, smtpPort: Number(e.target.value) || 465 } })}
            />
          </div>
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className={labelCls}>账号（用户名）</label>
            <input
              className={fieldCls}
              value={form.email.username}
              onChange={(e) => setForm({ ...form, email: { ...form.email, username: e.target.value } })}
              placeholder="通常就是邮箱地址"
            />
          </div>
          <div>
            <label className={labelCls}>
              密码 / 授权码
              {view?.email.hasPass && (
                <span className="ml-2 font-normal text-emerald-600">已配置，留空表示不修改</span>
              )}
            </label>
            <input
              type="password"
              className={fieldCls}
              value={form.email.password}
              onChange={(e) => setForm({ ...form, email: { ...form.email, password: e.target.value } })}
              placeholder={view?.email.hasPass ? '••••••••（留空沿用）' : '邮箱密码或 SMTP 授权码'}
            />
          </div>
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className={labelCls}>发件人地址</label>
            <input
              className={fieldCls}
              value={form.email.from}
              onChange={(e) => setForm({ ...form, email: { ...form.email, from: e.target.value } })}
              placeholder="留空则用账号"
            />
          </div>
          <div>
            <label className={labelCls}>收件人</label>
            <input
              className={fieldCls}
              value={form.email.to}
              onChange={(e) => setForm({ ...form, email: { ...form.email, to: e.target.value } })}
              placeholder="a@example.com; b@example.com"
            />
          </div>
        </div>
        <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600">
          <input
            type="checkbox"
            checked={form.email.useTLS}
            onChange={(e) => setForm({ ...form, email: { ...form.email, useTLS: e.target.checked } })}
            className="h-4 w-4 rounded border-slate-300"
          />
          使用 SSL/TLS 加密连接（465 端口勾上；不发加密邮件才取消）
        </label>
        <TestButton channel="email" testing={testing} onClick={test} />
      </ChannelCard>

      {/* 消息模板 */}
      <Card>
        <CardHeader
          title="消息内容模板"
          action={
            <button
              type="button"
              onClick={() => setForm({ ...form, message: DEFAULT_MESSAGE })}
              className="rounded-md px-2 py-1 text-xs font-medium text-slate-500 transition hover:bg-slate-100"
            >
              恢复默认
            </button>
          }
        />
        <p className={hintCls + ' mb-2'}>
          三种渠道共用这份正文。可用占位符：{' '}
          <code className="rounded bg-slate-100 px-1">{'#{service_name}'}</code>{' '}
          <code className="rounded bg-slate-100 px-1">{'#{address}'}</code>{' '}
          <code className="rounded bg-slate-100 px-1">{'#{protocol}'}</code>{' '}
          <code className="rounded bg-slate-100 px-1">{'#{internal_port}'}</code>{' '}
          <code className="rounded bg-slate-100 px-1">{'#{updated_at}'}</code>
          ，其它可用字段见 Webhook 文档。
        </p>
        <textarea
          className={fieldCls + ' min-h-28 resize-y font-mono text-xs leading-relaxed'}
          value={form.message}
          onChange={(e) => setForm({ ...form, message: e.target.value })}
        />
      </Card>

      <div className="flex items-center gap-3">
        <button
          onClick={save}
          disabled={saving}
          className="inline-flex items-center gap-2 rounded-xl bg-blue-500 px-5 py-2.5 text-sm font-semibold text-white shadow-sm shadow-blue-500/20 transition hover:bg-blue-600 disabled:opacity-50"
        >
          <Save className="h-4 w-4" />
          {saving ? '保存中…' : '保存设置'}
        </button>
        <span className="text-xs text-slate-400">密钥类信息只保存在本机，不会出现在接口返回里。</span>
      </div>

      <div className="pointer-events-none fixed bottom-6 left-1/2 z-[60] flex -translate-x-1/2 flex-col items-center gap-2">
        {toasts.map((t) => (
          <div key={t.id} className="rounded-lg bg-slate-900/85 px-4 py-2 text-sm text-white shadow-lg">
            {t.text}
          </div>
        ))}
      </div>
    </div>
  )
}

function TestButton({
  channel,
  testing,
  onClick,
}: {
  channel: NotifyChannel
  testing: NotifyChannel | null
  onClick: (c: NotifyChannel) => void
}) {
  const label = { wecom: '企业微信', dingtalk: '钉钉', email: '邮箱' }[channel]
  return (
    <button
      type="button"
      onClick={() => onClick(channel)}
      disabled={testing !== null}
      className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-600 transition hover:border-blue-300 hover:text-blue-600 disabled:opacity-50"
    >
      {testing === channel ? (
        <CheckCircle2 className="h-3.5 w-3.5 animate-pulse" />
      ) : (
        <Send className="h-3.5 w-3.5" />
      )}
      {testing === channel ? '发送中…' : `发送测试（${label}）`}
    </button>
  )
}
