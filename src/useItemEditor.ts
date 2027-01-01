import * as React from 'react'
import { resolveDefaultTargetKind, targetKindDefinition, type CategoryDefinition } from './categoryRegistry'
import { clipboardImageDataUrlFromClipboard } from './clipboardImage'
import type { ToastCenter } from './feedback/center'
import { groupIdForPage } from './groupMembership'
import { resolveGroupSelection } from './groupSelection'
import {
  iconAppearanceCandidateFromWebIcon,
  importedIconCandidateId,
  sameDesktopIcon,
  systemIconCandidateIdForTarget,
  upsertIconCandidate,
  upsertIconCandidates,
} from './iconAppearanceModel'
import {
  assertItemCreationTarget,
  containerItemCreationTarget,
  desktopItemCreationTarget,
  type ItemCreationTarget,
} from './itemCreationTarget'
import type {
  CategoryWorkspaceView,
  CollectionContainer,
  CollectionItem,
  CollectionItemFormState,
  CollectionTargetKind,
  DesktopAsset,
  DesktopIcon,
  DirectClient,
  IconAppearanceCandidate,
  WebIconDiscoveryResult,
} from './types'
import {
  EMPTY_ITEM_FORM,
  createEmptyItemForm,
  createGroupID,
  createID,
  deriveNameFromTarget,
  errorMessage,
  itemFormFromItem,
  itemTemplate,
} from './utils'
import { isAutoDiscoverableWebUrl, shouldTriggerImmediateAutoDiscovery, stripWebIconCandidates } from './webIconAutoDiscovery'
import { useWebIconDiscoverySession } from './webIconDiscoverySession'

export type CollectionItemFormPayload = Omit<CollectionItem, 'name' | 'icon'> & {
  name?: string
  icon?: DesktopIcon | null
}

type UseItemEditorOptions = {
  client: DirectClient | null
  clientRef: React.MutableRefObject<DirectClient | null>
  doc: CategoryWorkspaceView
  groupId: string
  activeCategory: CategoryDefinition
  targetKindOrder: readonly CollectionTargetKind[]
  toast: ToastCenter
  requestParams(params?: Record<string, unknown>): Record<string, unknown>
  applyWorkspace(nextDoc: CategoryWorkspaceView): void
  commitGroupSelection(resolvedGroupId: string): void
  closeContextMenu(): void
  pickImagePath(): Promise<string | null>
  readSystemIconDataUrl(path: string): Promise<string>
  pickTargetPath(command: string): Promise<string | null>
}

export function useItemEditor(options: UseItemEditorOptions) {
  const {
    client,
    clientRef,
    doc,
    groupId,
    activeCategory,
    targetKindOrder,
    toast,
    requestParams,
    applyWorkspace,
    commitGroupSelection,
    closeContextMenu,
    pickImagePath,
    readSystemIconDataUrl,
    pickTargetPath,
  } = options
  const showToast = toast.show

  const [editing, setEditing] = React.useState<CollectionItem | null>(null)
  const [form, setForm] = React.useState<CollectionItemFormState>(EMPTY_ITEM_FORM)
  const [itemSaving, setItemSaving] = React.useState(false)
  const [itemIconLoading, setItemIconLoading] = React.useState(false)
  const itemDialogSessionSeqRef = React.useRef(0)
  const lastWebIconUrlRef = React.useRef('')
  const webIconDiscovery = useWebIconDiscoverySession()
  const webIconAutoSelectRef = React.useRef(false)
  const editingTargetKind = targetKindDefinition(form.targetKind)

  const cancelWebIconDiscovery = React.useCallback(() => {
    webIconAutoSelectRef.current = false
    webIconDiscovery.cancel()
    toast.clear('icon-discovery')
  }, [toast, webIconDiscovery])

  function closeItemDialog() {
    itemDialogSessionSeqRef.current += 1
    lastWebIconUrlRef.current = ''
    cancelWebIconDiscovery()
    setItemIconLoading(false)
    setEditing(null)
  }

  function updateItemForm(nextForm: CollectionItemFormState) {
    const targetChanged = nextForm.target !== form.target
    const kindChanged = nextForm.targetKind !== form.targetKind
    if (!targetChanged && !kindChanged) {
      setForm(nextForm)
      return
    }
    if (nextForm.targetKind !== 'url') {
      cancelWebIconDiscovery()
      lastWebIconUrlRef.current = ''
      setForm({ ...nextForm, icon: stripWebIconCandidates(nextForm.icon) })
      return
    }
    const cleanedIcon = stripWebIconCandidates(nextForm.icon)
    cancelWebIconDiscovery()
    setForm({ ...nextForm, icon: cleanedIcon })
    const trimmed = nextForm.target.trim()
    if (isAutoDiscoverableWebUrl(trimmed)) {
      const immediate = kindChanged || shouldTriggerImmediateAutoDiscovery(form.target, nextForm.target)
      const allowAutoSelect = !cleanedIcon.draftIcon && !cleanedIcon.draftDataUrl
      void fetchFormWebIcons({ targetOverride: trimmed, automatic: true, delayMs: immediate ? 0 : 450, allowAutoSelect })
    } else {
      lastWebIconUrlRef.current = ''
    }
  }

  function handleItemTargetBlur() {
    if (!editing || form.targetKind !== 'url') return
    const trimmed = form.target.trim()
    if (!isAutoDiscoverableWebUrl(trimmed)) return
    const pendingAutomatic = webIconDiscovery.progress.active && webIconDiscovery.progress.automatic && webIconDiscovery.progress.found === 0
    if (pendingAutomatic || lastWebIconUrlRef.current !== trimmed) {
      void fetchFormWebIcons({
        targetOverride: trimmed,
        automatic: true,
        delayMs: 0,
        allowAutoSelect: !form.icon.draftIcon && !form.icon.draftDataUrl,
      })
    }
  }

  function openAddFromTarget(resolveTarget: () => ItemCreationTarget) {
    itemDialogSessionSeqRef.current += 1
    lastWebIconUrlRef.current = ''
    cancelWebIconDiscovery()
    setItemIconLoading(false)
    try {
      const target = resolveTarget()
      const defaultKind = resolveDefaultTargetKind(activeCategory.allowedTargetKinds, targetKindOrder)
      setEditing(itemTemplate(defaultKind, target.groupId, target.containerId))
      setForm(createEmptyItemForm(target.groupId, defaultKind))
    } catch (e) {
      showToast(errorMessage(e, '请先创建分组，再添加收藏项'), 'error')
    }
  }

  function openAdd() {
    openAddFromTarget(() => desktopItemCreationTarget(doc, resolveGroupSelection(doc, groupId)))
  }

  function openAddInContainer(container: CollectionContainer) {
    openAddFromTarget(() => containerItemCreationTarget(doc, container))
  }

  function openEdit(item: CollectionItem) {
    itemDialogSessionSeqRef.current += 1
    lastWebIconUrlRef.current = ''
    cancelWebIconDiscovery()
    setItemIconLoading(false)
    setEditing(item)
    setForm(itemFormFromItem(item))
    closeContextMenu()
    if (item.target.kind === 'url' && !item.icon && isAutoDiscoverableWebUrl(item.target.url)) {
      void fetchFormWebIcons({
        targetOverride: item.target.url.trim(),
        automatic: true,
        delayMs: 0,
        allowAutoSelect: true,
        sessionSeq: itemDialogSessionSeqRef.current,
      })
    }
  }

  function updateFormIconDraft(icon: DesktopIcon | null) {
    webIconAutoSelectRef.current = false
    setForm(current => ({ ...current, icon: { ...current.icon, draftIcon: icon, draftCandidateId: undefined, draftDataUrl: undefined } }))
  }

  function selectFormIconCandidate(candidate: IconAppearanceCandidate) {
    webIconAutoSelectRef.current = false
    setForm(current => ({
      ...current,
      icon: {
        ...current.icon,
        draftIcon: candidate.icon || null,
        draftCandidateId: candidate.id,
        draftDataUrl: candidate.dataUrl,
      },
    }))
  }

  async function resolveFormDraftIcon(): Promise<DesktopIcon | null> {
    if (!form.icon.draftDataUrl) return form.icon.draftIcon
    if (!client) throw new Error('后台未连接，无法保存图标')
    const asset = await client.request<DesktopAsset>('collections.assets.import', { kind: 'icon', dataUrl: form.icon.draftDataUrl })
    return { kind: 'image', assetId: asset.id }
  }

  async function importIconDataUrl(dataUrl: string, label: string, sessionSeq = itemDialogSessionSeqRef.current) {
    if (!client || sessionSeq !== itemDialogSessionSeqRef.current) return
    webIconAutoSelectRef.current = false
    const asset = await client.request<DesktopAsset>('collections.assets.import', { kind: 'icon', dataUrl })
    if (sessionSeq !== itemDialogSessionSeqRef.current) return
    client.warmIcons([asset.id], 'high')
    const icon: DesktopIcon = { kind: 'image', assetId: asset.id }
    setForm(current => ({
      ...current,
      icon: {
        draftIcon: icon,
        candidates: upsertIconCandidate(current.icon.candidates, { id: importedIconCandidateId(asset.id), label, icon }),
      },
    }))
  }

  async function pasteFormIconImage() {
    if (!client || !editing) return
    const sessionSeq = itemDialogSessionSeqRef.current
    setItemIconLoading(true)
    try {
      const dataUrl = await clipboardImageDataUrlFromClipboard()
      await importIconDataUrl(dataUrl, '剪贴板图片', sessionSeq)
    } catch (e) {
      if (sessionSeq === itemDialogSessionSeqRef.current) showToast(errorMessage(e, '粘贴剪贴板图片失败'), 'error')
    } finally {
      if (sessionSeq === itemDialogSessionSeqRef.current) setItemIconLoading(false)
    }
  }

  async function fetchFormSystemIcon() {
    if (!client || !editing) return
    const target = form.target.trim()
    const targetError = editingTargetKind.validateTarget(target)
    if (targetError) { showToast(targetError, 'error'); return }
    const sessionSeq = itemDialogSessionSeqRef.current
    setItemIconLoading(true)
    try {
      const dataUrl = await readSystemIconDataUrl(target)
      if (sessionSeq !== itemDialogSessionSeqRef.current) return
      const asset = await client.request<DesktopAsset>('collections.assets.import', { kind: 'icon', dataUrl })
      if (sessionSeq !== itemDialogSessionSeqRef.current) return
      client.warmIcons([asset.id], 'high')
      const icon: DesktopIcon = { kind: 'image', assetId: asset.id }
      setForm(current => ({
        ...current,
        icon: {
          draftIcon: icon,
          candidates: upsertIconCandidate(current.icon.candidates, { id: systemIconCandidateIdForTarget(target), label: '系统图标', icon }),
        },
      }))
    } catch (e) {
      if (sessionSeq === itemDialogSessionSeqRef.current) showToast(errorMessage(e, '获取系统图标失败'), 'error')
    } finally {
      if (sessionSeq === itemDialogSessionSeqRef.current) setItemIconLoading(false)
    }
  }

  async function fetchFormWebIcons(fetchOptions?: {
    targetOverride?: string
    automatic?: boolean
    delayMs?: number
    allowAutoSelect?: boolean
    sessionSeq?: number
  }) {
    const activeClient = clientRef.current
    if (!activeClient) return
    const automatic = Boolean(fetchOptions?.automatic)
    const target = (fetchOptions?.targetOverride ?? form.target).trim()
    const targetError = targetKindDefinition('url').validateTarget(target)
    if (targetError) {
      if (!automatic) showToast(targetError, 'error')
      return
    }
    const sessionSeq = fetchOptions?.sessionSeq ?? itemDialogSessionSeqRef.current
    lastWebIconUrlRef.current = target
    const session = webIconDiscovery.start(automatic)
    if (!automatic) {
      toast.put('icon-discovery', { kind: 'progress', message: '正在获取网页图标…' })
    } else {
      toast.clear('icon-discovery')
    }
    webIconAutoSelectRef.current = fetchOptions?.allowAutoSelect ?? (!form.icon.draftIcon && !form.icon.draftDataUrl)
    try {
      const payload = fetchOptions?.delayMs ? { url: target, delayMs: fetchOptions.delayMs } : { url: target }
      const result = await activeClient.request<WebIconDiscoveryResult>('collections.web-icons.discover', payload, {
        signal: session.abortController.signal,
        onProgress: (event, progressPayload) => {
          if (event !== 'candidate') throw new Error(`未知网页图标进度事件: ${event}`)
          if (!webIconDiscovery.isCurrent(session) || sessionSeq !== itemDialogSessionSeqRef.current) return
          const iconCandidate = iconAppearanceCandidateFromWebIcon(progressPayload)
          if (iconCandidate.icon?.kind === 'image') activeClient.warmIcons([iconCandidate.icon.assetId], 'high')
          setForm(current => {
            const candidates = upsertIconCandidate(current.icon.candidates, iconCandidate)
            const shouldSelectCandidate = webIconAutoSelectRef.current && iconCandidate.automatic
            if (shouldSelectCandidate) webIconAutoSelectRef.current = false
            return {
              ...current,
              icon: {
                ...current.icon,
                draftIcon: shouldSelectCandidate ? iconCandidate.icon || null : current.icon.draftIcon,
                draftCandidateId: shouldSelectCandidate ? iconCandidate.id : current.icon.draftCandidateId,
                draftDataUrl: shouldSelectCandidate ? iconCandidate.dataUrl : current.icon.draftDataUrl,
                candidates,
              },
            }
          })
          webIconDiscovery.reportCandidate(session)
          if (!automatic) {
            toast.put('icon-discovery', { kind: 'progress', message: `正在获取网页图标 · 已找到 ${session.found} 个` })
          }
        },
      })
      if (!webIconDiscovery.isCurrent(session) || sessionSeq !== itemDialogSessionSeqRef.current) return
      if (!result.candidates.length) {
        webIconDiscovery.finish(session, { status: 'empty', message: '未发现可加载的网页图标，保存后将保持默认外观。' })
        if (!automatic) toast.put('icon-discovery', { kind: 'error', message: '未发现可用网页图标', actions: [{ label: '重试', run: () => void fetchFormWebIcons() }] })
        return
      }
      const iconCandidates = result.candidates.map(iconAppearanceCandidateFromWebIcon)
      setForm(current => {
        const candidates = upsertIconCandidates(current.icon.candidates, iconCandidates)
        const selectedCandidate = iconCandidates.find(candidate => candidate.id === current.icon.draftCandidateId) || (webIconAutoSelectRef.current ? iconCandidates.find(candidate => candidate.automatic) : null)
        if (selectedCandidate && webIconAutoSelectRef.current) webIconAutoSelectRef.current = false
        if (!selectedCandidate) return { ...current, icon: { ...current.icon, candidates } }
        return { ...current, icon: { ...current.icon, draftIcon: selectedCandidate.icon || null, draftCandidateId: selectedCandidate.id, draftDataUrl: selectedCandidate.dataUrl, candidates } }
      })
      webIconDiscovery.finish(session, { status: 'found' })
      if (!automatic) {
        toast.put('icon-discovery', { kind: 'success', message: `已获取 ${result.candidates.length} 个网页图标` })
      }
    } catch (e) {
      if (!webIconDiscovery.isCurrent(session) || sessionSeq !== itemDialogSessionSeqRef.current) return
      if (automatic) {
        webIconDiscovery.finish(session, { status: 'empty', message: '暂未获取到可用图标，保存后会自动重试或保持默认外观。' })
      } else {
        const message = errorMessage(e, '获取网页图标失败')
        webIconDiscovery.finish(session, { status: 'error', message })
        toast.put('icon-discovery', {
          kind: 'error',
          message,
          actions: [{ label: '重试', run: () => void fetchFormWebIcons() }],
        })
      }
    } finally {
      if (webIconDiscovery.isCurrent(session)) {
        webIconDiscovery.finish(session)
        webIconAutoSelectRef.current = false
      }
    }
  }

  async function pickFormIconImage() {
    if (!client || !editing) return
    const sessionSeq = itemDialogSessionSeqRef.current
    setItemIconLoading(true)
    try {
      const sourcePath = await pickImagePath()
      if (!sourcePath || sessionSeq !== itemDialogSessionSeqRef.current) return
      const asset = await client.request<DesktopAsset>('collections.assets.import', { kind: 'icon', sourcePath })
      if (sessionSeq !== itemDialogSessionSeqRef.current) return
      client.warmIcons([asset.id], 'high')
      const icon: DesktopIcon = { kind: 'image', assetId: asset.id }
      setForm(current => ({
        ...current,
        icon: {
          draftIcon: icon,
          candidates: upsertIconCandidate(current.icon.candidates, { id: importedIconCandidateId(asset.id), label: '导入图片', icon }),
        },
      }))
    } catch (e) {
      if (sessionSeq === itemDialogSessionSeqRef.current) showToast(errorMessage(e, '导入图标图片失败'), 'error')
    } finally {
      if (sessionSeq === itemDialogSessionSeqRef.current) setItemIconLoading(false)
    }
  }

  async function pickItemTarget() {
    const pickCommand = editingTargetKind.pickCommand
    if (!pickCommand) return
    try {
      const target = await pickTargetPath(pickCommand)
      if (target) setForm(current => ({ ...current, target, name: current.name || deriveNameFromTarget(target) }))
    } catch (e) {
      showToast(errorMessage(e, editingTargetKind.pickError), 'error')
    }
  }

  async function saveItem() {
    if (!client || !editing) return
    const targetKindDef = targetKindDefinition(form.targetKind)
    const targetValue = form.target.trim()
    const targetError = targetKindDef.validateTarget(targetValue)
    if (targetError) { showToast(targetError, 'error'); return }
    const name = targetKindDef.id === 'url' ? form.name.trim() : (form.name.trim() || deriveNameFromTarget(targetValue)).trim()
    if (!name && (targetKindDef.id !== 'url' || editing.id)) { showToast('名称不能为空', 'error'); return }
    itemDialogSessionSeqRef.current += 1
    lastWebIconUrlRef.current = ''
    cancelWebIconDiscovery()
    setItemIconLoading(false)
    setItemSaving(true)
    try {
      const now = Date.now()
      const nowText = new Date(now).toISOString()
      let targetGroupId = groupIdForPage(form.groupId)
      const newGroupName = form.newGroupName.trim()
      if (editing.containerId) {
        if (newGroupName) { showToast('收纳夹内项目跟随收纳夹分组，不能新建分组', 'error'); return }
        try { assertItemCreationTarget(doc, { groupId: targetGroupId, containerId: editing.containerId }) }
        catch (e) { showToast(errorMessage(e, '收纳夹内项目必须属于收纳夹所在分组'), 'error'); return }
      }
      let targetDoc = doc
      if (newGroupName) {
        const newGroupId = createGroupID()
        const afterGroupAdd = await client.request<CategoryWorkspaceView>('collections.groups.add', requestParams({ group: { id: newGroupId, name: newGroupName } }))
        applyWorkspace(afterGroupAdd)
        targetDoc = afterGroupAdd
        targetGroupId = newGroupId
      }
      if (!newGroupName && !doc.groups.some(group => group.id === targetGroupId)) { showToast('请选择有效分类', 'error'); return }
      assertItemCreationTarget(targetDoc, { groupId: targetGroupId, containerId: editing.containerId })
      const draftIcon = await resolveFormDraftIcon()
      const payload: CollectionItemFormPayload = {
        id: editing.id || createID(),
        name: editing.id && name === editing.name ? undefined : name,
        target: targetKindDef.buildTarget(targetValue),
        groupId: targetGroupId,
        pageOrder: editing.pageOrder,
        containerId: editing.containerId,
        createdAt: editing.createdAt || nowText,
        updatedAt: nowText,
        createdAtMs: editing.createdAtMs || now,
        updatedAtMs: now,
        layout: editing.layout,
        icon: editing.id && sameDesktopIcon(editing.icon, draftIcon) ? undefined : draftIcon,
      }
      const nextDoc = await client.request<CategoryWorkspaceView>(editing.id ? 'collections.items.update' : 'collections.items.add', requestParams({ item: payload }))
      applyWorkspace(nextDoc)
      setEditing(null)
      if (newGroupName) commitGroupSelection(targetGroupId)
    } catch (e) {
      showToast(errorMessage(e, `保存${targetKindDef.singularLabel}失败`), 'error')
    } finally {
      setItemSaving(false)
    }
  }

  return {
    editing,
    setEditing,
    form,
    itemSaving,
    itemIconLoading,
    setItemIconLoading,
    itemDialogSessionSeqRef,
    webIconDiscovery,
    cancelWebIconDiscovery,
    closeItemDialog,
    updateItemForm,
    handleItemTargetBlur,
    openAdd,
    openAddInContainer,
    openEdit,
    updateFormIconDraft,
    selectFormIconCandidate,
    importIconDataUrl,
    pasteFormIconImage,
    fetchFormSystemIcon,
    fetchFormWebIcons,
    pickFormIconImage,
    pickItemTarget,
    saveItem,
  }
}
