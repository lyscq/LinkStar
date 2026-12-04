import { useCallback, useEffect, useState } from 'react'
import { RotateCw, Search, Settings2, Trash2, X } from 'lucide-react'
import { Card, CardHeader } from '../components/Card'
import * as api from '../lib/api'
import type { LogClearConfig, LogClearMode, LogClearPeriod, LogEntry } from '../types'

const levelStyle: Record<string, string> = {
  error: 'bg-rose-50 text-rose-600',
  fatal: 'bg-rose-50 text-rose-600',
  panic: 'bg-rose-50 text-rose-600',
  warning: 'bg-amber-50 text-amber-600',
  warn: 'bg-amber-50 text-amber-600',
  info: 'bg-blue-50 text-blue-600',
  debug: 'bg-slate-100 text-slate-500',
  trace: 'bg-slate-100 text-slate-500',
}

const levelFilters = [
  { value: '', label: '全部' },
  { value: 'error', label: '错误' },
  { value: 'warning', label: '警告' },
  { value: 'info', label: '信息' },
  { value: 'debug', label: '调试' },
]

const clearModes: { value: LogClearMode; label: string }[] = [
  { value: 'manual', label: '手动清除' },
  { value: 'auto', label: '自动清除' },
]

const clearPeriods: { value: LogClearPeriod; label: string }[] = [
  { value: 'week', label: '1周' },
  { value: 'halfMonth', label: '半月' },
  { value: 'month', label: '月' },
  { value: 'year', label: '年' },
]

const periodLabel: Record<LogClearPeriod, string> = {
  week: '1 周',
  halfMonth: '半月',
  month: '1 个月',
  year: '1 年',
}

export function Logs() {
  const [days, setDays] = useState<string[]>([])
  const [day, setDay] = useState('')
  const [level, setLevel] = useState('')
  const [keyword, setKeyword] = useState('')
  // 输入框和真正发出去的关键字分开，不然每敲一个字都打一次接口
  const [search, setSearch] = useState('')
  const [rows, setRows] = useState<LogEntry[]>([])
  const [truncated, setTruncated] = useState(false)
  const [loading, setLoading] = useState(false)
  const [err, setErr] = useState('')
  const [notice, setNotice] = useState('')
  const [clearing, setClearing] = useState(false)
  const [clearCfg, setClearCfg] = useState<LogClearConfig | null>(null)
  const [clearDraft, setClearDraft] = useState<LogClearConfig>({ mode: 'manual', period: 'week' })
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [savingCfg, setSavingCfg] = useState(false)
  // 清除后日期和文件都变了，靠这个计数器强制重新拉一次当前日期的日志
  const [reloadKey, setReloadKey] = useState(0)

  const loadDays = useCallback(() => {
    return api.getLogDays().then((d) => {
      setDays(d)
      // 清完之后旧日期已经不在了，别把它留在下拉框里
      setDay((cur) => (cur && d.includes(cur) ? cur : d[0] || ''))
    })
  }, [])

  useEffect(() => {
    loadDays().catch((e) => setErr(e instanceof Error ? e.message : String(e)))
    api
      .getLogClearConfig()
      .then((cfg) => {
        setClearCfg(cfg)
        setClearDraft(cfg)
      })
      .catch((e) => setErr(e instanceof Error ? e.message : String(e)))
  }, [loadDays])

  const refresh = useCallback(async () => {
    if (!day) return
    setLoading(true)
    try {
      const r = await api.getLogs({ day, level, keyword: search, limit: 500 })
      setRows(r.list || [])
      setTruncated(r.truncated)
      setErr('')
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
      setRows([])
    } finally {
      setLoading(false)
    }
  }, [day, level, search])

  useEffect(() => {
    refresh()
  }, [refresh, reloadKey])

  const clearAll = async () => {
    if (!window.confirm('确认清除全部运行日志？所有日期的日志都会被删除，且无法恢复。')) return
    setClearing(true)
    setNotice('')
    try {
      const { msg } = await api.clearLogs()
      await loadDays()
      setRows([])
      setNotice(msg || '已清除全部日志')
      setErr('')
      setReloadKey((k) => k + 1)
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setClearing(false)
    }
  }

  const toggleSettings = () => {
    if (clearCfg) setClearDraft(clearCfg)
    setSettingsOpen((v) => !v)
  }

  const saveClearSettings = async () => {
    setSavingCfg(true)
    setNotice('')
    try {
      const saved = await api.saveLogClearConfig(clearDraft)
      setClearCfg(saved)
      setSettingsOpen(false)
      setNotice(
        saved.mode === 'auto'
          ? `已开启自动清除：保留最近 ${periodLabel[saved.period]} 的日志`
          : '已设为手动清除，只有点「清除全部」才会删除日志',
      )
      await loadDays()
      setReloadKey((k) => k + 1)
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setSavingCfg(false)
    }
  }

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader
          title="运行日志"
          action={
            <div className="flex items-center gap-2">
              <div className="relative">
                <button
                  onClick={toggleSettings}
                  title="设置手动清除或自动清除"
                  className="flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-600 transition hover:bg-slate-50"
                >
                  <Settings2 className="h-3.5 w-3.5" /> 清除设置
                </button>
                {settingsOpen && (
                  <div className="absolute right-0 top-full z-20 mt-2 w-72 rounded-xl border border-slate-200 bg-white p-4 text-left shadow-lg">
                    <div className="mb-3 flex items-center justify-between">
                      <span className="text-sm font-bold text-slate-800">清除设置</span>
                      <button
                        onClick={() => setSettingsOpen(false)}
                        aria-label="关闭清除设置"
                        className="rounded p-0.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-600"
                      >
                        <X className="h-4 w-4" />
                      </button>
                    </div>

                    <div className="text-xs font-semibold text-slate-500">清除方式</div>
                    <div className="mt-1.5 grid grid-cols-2 gap-2">
                      {clearModes.map((m) => (
                        <button
                          key={m.value}
                          onClick={() => setClearDraft((d) => ({ ...d, mode: m.value }))}
                          className={`rounded-lg border px-2 py-1.5 text-xs font-semibold transition ${
                            clearDraft.mode === m.value
                              ? 'border-blue-500 bg-blue-50 text-blue-600'
                              : 'border-slate-200 text-slate-600 hover:bg-slate-50'
                          }`}
                        >
                          {m.label}
                        </button>
                      ))}
                    </div>

                    {clearDraft.mode === 'auto' && (
                      <>
                        <div className="mt-4 text-xs font-semibold text-slate-500">自动清除周期</div>
                        <div className="mt-1.5 grid grid-cols-4 gap-1.5">
                          {clearPeriods.map((p) => (
                            <button
                              key={p.value}
                              onClick={() => setClearDraft((d) => ({ ...d, period: p.value }))}
                              className={`rounded-lg border px-1 py-1.5 text-xs font-semibold transition ${
                                clearDraft.period === p.value
                                  ? 'border-blue-500 bg-blue-50 text-blue-600'
                                  : 'border-slate-200 text-slate-600 hover:bg-slate-50'
                              }`}
                            >
                              {p.label}
                            </button>
                          ))}
                        </div>
                        <p className="mt-2 text-[11px] leading-relaxed text-slate-400">
                          每 10 分钟检查一次，自动删除超过保留周期的日期目录；当天的日志不会被删。
                        </p>
                      </>
                    )}

                    <button
                      onClick={saveClearSettings}
                      disabled={savingCfg}
                      className="mt-4 w-full rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-blue-600 disabled:opacity-50"
                    >
                      {savingCfg ? '保存中…' : '保存设置'}
                    </button>
                  </div>
                )}
              </div>
              <button
                onClick={clearAll}
                disabled={clearing}
                title="删除所有日期的运行日志，不可恢复"
                className="flex items-center gap-1 rounded-lg border border-rose-200 px-2.5 py-1 text-xs font-semibold text-rose-600 transition hover:bg-rose-50 disabled:opacity-50"
              >
                <Trash2 className={`h-3.5 w-3.5 ${clearing ? 'animate-pulse' : ''}`} /> {clearing ? '清除中…' : '清除全部'}
              </button>
              <button
                onClick={() => refresh()}
                disabled={loading}
                className="flex items-center gap-1 rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-semibold text-slate-600 transition hover:bg-slate-50 disabled:opacity-50"
              >
                <RotateCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} /> 刷新
              </button>
            </div>
          }
        />

        <div className="flex flex-wrap items-center gap-2">
          <select
            value={day}
            onChange={(e) => setDay(e.target.value)}
            className="h-9 rounded-lg border border-slate-200 bg-white px-2.5 text-sm text-slate-700 outline-none focus:border-blue-400"
          >
            {days.length === 0 && <option value="">暂无日志</option>}
            {days.map((d) => (
              <option key={d} value={d}>
                {d}
              </option>
            ))}
          </select>

          <div className="flex overflow-hidden rounded-lg border border-slate-200">
            {levelFilters.map((f) => (
              <button
                key={f.value}
                onClick={() => setLevel(f.value)}
                className={`px-3 py-1.5 text-xs font-semibold transition ${
                  level === f.value ? 'bg-blue-500 text-white' : 'bg-white text-slate-600 hover:bg-slate-50'
                }`}
              >
                {f.label}
              </button>
            ))}
          </div>

          <div className="relative min-w-[14rem] flex-1">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
            <input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') setSearch(keyword.trim())
              }}
              onBlur={() => setSearch(keyword.trim())}
              placeholder="搜索日志内容，回车生效"
              className="h-9 w-full rounded-lg border border-slate-200 bg-white pl-9 pr-3 text-sm text-slate-600 outline-none transition focus:border-blue-400"
            />
          </div>
        </div>

        {err && (
          <div className="mt-3 rounded-lg bg-rose-50 px-3 py-2 text-xs text-rose-600">{err}</div>
        )}
        {notice && (
          <div className="mt-3 rounded-lg bg-emerald-50 px-3 py-2 text-xs text-emerald-600">{notice}</div>
        )}
      </Card>

      <Card className="p-0">
        <div className="flex items-center justify-between px-5 py-3 text-xs text-slate-400">
          <span>最新 {rows.length} 条在最上面</span>
          {/* 只从文件尾部读了一段，别让用户以为一整天就这些 */}
          {truncated && <span>日志文件较大，只读了最近的一段</span>}
        </div>

        {rows.length === 0 ? (
          <div className="px-5 pb-6 text-sm text-slate-400">{loading ? '读取中…' : '没有匹配的日志'}</div>
        ) : (
          <ul className="divide-y divide-slate-100 border-t border-slate-100">
            {rows.map((r, i) => (
              <li
                key={`${r.time}-${i}`}
                className="flex flex-wrap items-start gap-x-3 gap-y-1 px-4 py-2 hover:bg-slate-50/70 sm:flex-nowrap sm:px-5"
              >
                <span className="shrink-0 pt-0.5 font-mono text-[11px] text-slate-400">{r.time || '—'}</span>
                <span
                  className={`h-fit shrink-0 rounded px-1.5 py-0.5 text-[10px] font-bold uppercase ${
                    levelStyle[r.level] || 'bg-slate-100 text-slate-500'
                  }`}
                >
                  {r.level || 'log'}
                </span>
                {/* 手机上一行塞不下时间+级别+正文，正文就单独占一行，别被挤成一列一个字 */}
                <span className="w-full min-w-0 sm:w-auto sm:flex-1">
                  <span className="block whitespace-pre-wrap break-all text-xs text-slate-700">{r.message}</span>
                  {r.caller && (
                    <span className="mt-0.5 block break-all font-mono text-[10px] text-slate-400">{r.caller}</span>
                  )}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  )
}
