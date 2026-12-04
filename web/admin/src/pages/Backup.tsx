import { useCallback, useEffect, useRef, useState } from 'react'
import {
  CheckCircle2,
  DatabaseBackup,
  Download,
  Loader2,
  RefreshCw,
  ShieldAlert,
  Trash2,
  Upload,
} from 'lucide-react'
import { Card, CardHeader } from '../components/Card'
import * as api from '../lib/api'
import type { BackupInfo } from '../types'

// 备份范围，和后端 modules/backup 的 backupRoots 保持一致
const SCOPE = [
  'config/ 下全部设置：账号、STUN、DDNS、反向代理、证书、通知、首页布局与搜索引擎',
  'data/cert/ 证书链、私钥与 ACME 账户密钥',
  'data/icon/、data/wallpaper/ 首页图标与自定义壁纸',
]

const btnCls =
  'flex items-center gap-1.5 rounded-xl px-3 py-2 text-xs font-semibold transition disabled:opacity-60'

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
    window.setTimeout(() => setToasts((p) => p.filter((t) => t.id !== id)), 3200)
  }, [])
  return { toasts, show }
}

const fmtSize = (n: number) =>
  n < 1024
    ? `${n} B`
    : n < 1024 * 1024
      ? `${(n / 1024).toFixed(1)} KB`
      : `${(n / 1024 / 1024).toFixed(1)} MB`

const errText = (e: unknown) => (e instanceof Error ? e.message : '')

export function Backup() {
  const [items, setItems] = useState<BackupInfo[]>([])
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState('')
  const fileRef = useRef<HTMLInputElement>(null)
  const { toasts, show } = useToast()

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      setItems(await api.listBackups())
    } catch (e) {
      show('加载备份列表失败：' + errText(e))
    } finally {
      setLoading(false)
    }
  }, [show])

  useEffect(() => {
    refresh()
  }, [refresh])

  const create = async () => {
    setBusy('create')
    try {
      const r = await api.createBackup()
      show('备份成功：' + r.name)
      await refresh()
    } catch (e) {
      show('备份失败：' + errText(e))
    } finally {
      setBusy('')
    }
  }

  const download = async (name: string) => {
    setBusy('dl:' + name)
    try {
      await api.downloadBackup(name)
      show('已开始下载 ' + name)
    } catch (e) {
      show('下载失败：' + errText(e))
    } finally {
      setBusy('')
    }
  }

  const remove = async (name: string) => {
    if (!window.confirm(`确定删除备份 ${name}？此操作不可恢复。`)) return
    setBusy('del:' + name)
    try {
      await api.deleteBackup(name)
      show('已删除 ' + name)
      await refresh()
    } catch (e) {
      show('删除失败：' + errText(e))
    } finally {
      setBusy('')
    }
  }

  const restore = async (file: File) => {
    if (!file.name.toLowerCase().endsWith('.zip')) {
      show('请选择 .zip 格式的备份文件')
      return
    }
    if (
      !window.confirm(
        `确定用 ${file.name} 还原设置吗？\n\n当前设置会被同名文件覆盖，还原完成后需要重启 LinkStar 并重新登录。`,
      )
    ) {
      return
    }
    setBusy('restore')
    try {
      const r = await api.restoreBackup(file)
      show(`还原成功，共 ${r.files} 个文件。请重启 LinkStar 使全部设置生效。`)
    } catch (e) {
      show('还原失败：' + errText(e))
    } finally {
      setBusy('')
    }
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-bold text-slate-800">备份与还原</h1>
        <p className="mt-1 text-xs text-slate-500">
          把 LinkStar 的所有设置数据打包保存到本机，随时下载留存或上传还原。
        </p>
      </div>

      <div className="flex gap-3 rounded-2xl border border-amber-200 bg-amber-50 p-4 text-xs leading-relaxed text-amber-800">
        <ShieldAlert className="mt-0.5 h-4 w-4 shrink-0" />
        <div>
          备份文件包含管理密码哈希、JWT 密钥、SMTP 密码、证书私钥等敏感数据。请妥善保管，不要公开分享或上传到不可信的位置。
        </div>
      </div>

      <Card>
        <CardHeader
          title="创建备份"
          action={
            <button
              type="button"
              onClick={create}
              disabled={busy !== ''}
              className={`${btnCls} bg-blue-600 text-white hover:bg-blue-700`}
            >
              {busy === 'create' ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <DatabaseBackup className="h-3.5 w-3.5" />
              )}
              {busy === 'create' ? '备份中…' : '立即备份'}
            </button>
          }
        />
        <div className="text-xs leading-relaxed text-slate-500">
          <div>
            备份保存在服务端{' '}
            <code className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] text-slate-700">
              data/beifen/
            </code>{' '}
            目录，包含：
          </div>
          <ul className="mt-2 list-disc space-y-1 pl-5">
            {SCOPE.map((s) => (
              <li key={s}>{s}</li>
            ))}
          </ul>
          <div className="mt-2 text-slate-400">运行日志属于临时数据，不纳入备份。</div>
        </div>
      </Card>

      <Card>
        <CardHeader
          title="已有备份"
          action={
            <button
              type="button"
              onClick={refresh}
              disabled={loading || busy !== ''}
              className={`${btnCls} text-slate-600 ring-1 ring-slate-200 hover:bg-slate-50`}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </button>
          }
        />
        {loading ? (
          <div className="py-8 text-center text-xs text-slate-400">加载中…</div>
        ) : items.length === 0 ? (
          <div className="py-8 text-center text-xs text-slate-400">还没有备份，点上面的「立即备份」创建一份。</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-slate-100 text-[11px] text-slate-400">
                  <th className="py-2 pr-3 font-medium">文件名</th>
                  <th className="py-2 pr-3 font-medium">大小</th>
                  <th className="py-2 pr-3 font-medium">创建时间</th>
                  <th className="py-2 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody>
                {items.map((it) => (
                  <tr key={it.name} className="border-b border-slate-50 last:border-0">
                    <td className="py-2.5 pr-3 font-mono text-[11px] text-slate-700">{it.name}</td>
                    <td className="py-2.5 pr-3 text-slate-500">{fmtSize(it.size)}</td>
                    <td className="py-2.5 pr-3 text-slate-500">{new Date(it.time).toLocaleString('zh-CN')}</td>
                    <td className="py-2.5">
                      <div className="flex justify-end gap-2">
                        <button
                          type="button"
                          onClick={() => download(it.name)}
                          disabled={busy !== ''}
                          title="下载到本地留存"
                          className={`${btnCls} px-2 py-1 text-blue-600 hover:bg-blue-50`}
                        >
                          {busy === 'dl:' + it.name ? (
                            <Loader2 className="h-3.5 w-3.5 animate-spin" />
                          ) : (
                            <Download className="h-3.5 w-3.5" />
                          )}
                          下载
                        </button>
                        <button
                          type="button"
                          onClick={() => remove(it.name)}
                          disabled={busy !== ''}
                          title="删除服务端备份"
                          className={`${btnCls} px-2 py-1 text-rose-500 hover:bg-rose-50`}
                        >
                          {busy === 'del:' + it.name ? (
                            <Loader2 className="h-3.5 w-3.5 animate-spin" />
                          ) : (
                            <Trash2 className="h-3.5 w-3.5" />
                          )}
                          删除
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <Card>
        <CardHeader title="上传还原" />
        <input
          ref={fileRef}
          type="file"
          accept=".zip,application/zip"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0]
            e.target.value = '' // 同一个文件再选一次也要触发
            if (f) restore(f)
          }}
        />
        <div className="flex flex-wrap items-center gap-3">
          <button
            type="button"
            onClick={() => fileRef.current?.click()}
            disabled={busy === 'restore'}
            className={`${btnCls} text-slate-600 ring-1 ring-slate-200 hover:bg-slate-50`}
          >
            {busy === 'restore' ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Upload className="h-3.5 w-3.5" />
            )}
            {busy === 'restore' ? '还原中…' : '选择备份文件'}
          </button>
          <span className="text-[11px] leading-relaxed text-slate-500">
            选择此前下载的 .zip 备份包。还原会覆盖同名设置文件，完成后需重启 LinkStar 并重新登录。
          </span>
        </div>
      </Card>

      <div className="fixed bottom-5 right-5 z-50 flex flex-col gap-2">
        {toasts.map((t) => (
          <div
            key={t.id}
            className="flex max-w-sm items-center gap-2 rounded-xl bg-slate-900 px-4 py-2.5 text-xs leading-relaxed text-white shadow-lg"
          >
            <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
            {t.text}
          </div>
        ))}
      </div>
    </div>
  )
}
