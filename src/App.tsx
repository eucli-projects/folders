import * as React from 'react'
import { invoke } from '@tauri-apps/api/core'
import { listen } from '@tauri-apps/api/event'
import { Box } from '@mui/material'
import { ConfirmDialog, GroupDialog, SettingsDialog } from './AppDialogs'
import { TopBar } from './AppTopBar'
import { CollectionContextMenu } from './CollectionContextMenu'
import { ContainerOverlay } from './ContainerOverlay'
import { ContainerDialog } from './DesktopDialogs'
import { DesktopDragHint } from './DesktopDragHint'
import { DesktopWallpaper } from './DesktopWallpaper'
import { ImportItemsDialog, importTargetSignature } from './ImportItemsDialog'
import { ItemDialog } from './ItemDialog'
import { createDirectClient, getTauriWindowSafe, isTauriRuntime } from './backendClient'
import { DEFAULT_TARGET_KIND_ORDER, categoryDefinition, itemTargetValue, normalizeTargetKindOrder, orderedViewCategoryDefinitions } from './categoryRegistry'
import { clipboardImageDataUrlFromPasteEvent } from './clipboardImage'
import type { ClipboardPathInspection } from './clipboardTextTarget'
import { wallpaperDeckFromWorkspace, wallpaperDeckWithWorkspace } from './desktopWallpaperDeck'
import { AppFeedback } from './feedback/ConnectionToast'
import { useToast } from './feedback/Toast'
import { DragPortalCard } from './folder-grid/DragPortalCard'
import { FolderGridCanvas } from './folder-grid/FolderGridCanvas'
import { buildDesktopGridEntries, desktopEntryKey, filterDesktopGridEntries } from './folder-grid/desktopEntries'
import { createFolderGridMetrics, normalizeDesktopIconLayout } from './folder-grid/iconLayout'
import { DEFAULT_KEYBOARD_NAV_ORIGIN, normalizeKeyboardNavOrigin } from './folder-grid/keyboardNavigation'
import { useUnifiedDesktopDrag } from './folder-grid/useUnifiedDesktopDrag'
import { resolveGroupSelection } from './groupSelection'
import { collectWorkspaceIconAssetIds } from './iconAssetCache'
import type {
  BlankContextMenuState,
  CategoryWorkspace,
  CategoryWorkspaceView,
  CollectionCategoryId,
  CollectionContainer,
  CollectionItem,
  CollectionTargetKind,
  CollectionsHealth,
  ContextMenuState,
  DataDirStatus,
  DesktopGridEntry,
  DesktopWallpaperDeck,
  DirectClient,
  FoldersUiState,
  FwLaunchInfo,
  KeyboardNavOrigin,
  Phase,
} from './types'
import { useCollectionChanges } from './useCollectionChanges'
import { useCollectionShortcutNavigation } from './useCollectionShortcutNavigation'
import { useItemEditor } from './useItemEditor'
import { useWorkspaceMutations, type UIStatePatch } from './useWorkspaceMutations'
import {
  DEFAULT_GROUP_ID,
  DEFAULT_LAUNCH_INFO,
  DEFAULT_UI_STATE,
  DEFAULT_VIEW_CATEGORY_ID,
  DEFAULT_WORKSPACE_VIEW,
  EMPTY_GROUP_FORM,
  errorMessage,
  isInteractiveTarget,
} from './utils'
import { MetadataPanel } from './web-metadata/MetadataPanel'
import type { MetadataIntent } from './web-metadata/model'

type KeyboardGridSelection = { scopeKey: string; entryKey: string } | null

const appWindow = getTauriWindowSafe()
const CONTAINER_HOVER_OPEN_MS = 400

function warmWorkspaceIcons(targetClient: DirectClient | null, workspace: CategoryWorkspace, activeGroupId: string): void {
  if (!targetClient) return
  const { priority, background } = collectWorkspaceIconAssetIds(workspace, activeGroupId)
  if (priority.length) targetClient.warmIcons(priority, 'high')
  if (background.length) targetClient.warmIcons(background, 'low')
}

function warmAllCategoryIcons(targetClient: DirectClient): void {
  void targetClient.request<string[]>('collections.icons.list')
    .then(assetIds => {
      if (Array.isArray(assetIds) && assetIds.length) targetClient.warmIcons(assetIds, 'low')
    })
    .catch(() => {})
}

// 启动信息与初始命令只存在于 Tauri 宿主；浏览器开发桥接下安全降级为默认值。
async function readLaunchContext(): Promise<[FwLaunchInfo, string | null]> {
  if (!isTauriRuntime()) return [DEFAULT_LAUNCH_INFO, null]
  return Promise.all([
    invoke<FwLaunchInfo>('fw_launch_info').catch(() => DEFAULT_LAUNCH_INFO),
    invoke<string | null>('fw_initial_command').catch(() => null),
  ])
}

export function App() {
  const [launchInfo, setLaunchInfo] = React.useState<FwLaunchInfo>(DEFAULT_LAUNCH_INFO)
  const [status, setStatus] = React.useState<DataDirStatus | null>(null)
  const [client, setClient] = React.useState<DirectClient | null>(null)
  const [doc, setDoc] = React.useState<CategoryWorkspaceView>(DEFAULT_WORKSPACE_VIEW)
  const [wallpaperDeck, setWallpaperDeck] = React.useState<DesktopWallpaperDeck | null>(null)
  const [activeCategoryId, setActiveCategoryId] = React.useState<CollectionCategoryId>(DEFAULT_VIEW_CATEGORY_ID)
  const [phase, setPhase] = React.useState<Phase>('starting')
  const [lifecycleBusy, setLifecycleBusy] = React.useState(false)
  const [error, setError] = React.useState<string | null>(null)
  const toast = useToast()
  const showToast = toast.show
  const [search, setSearch] = React.useState('')
  const [groupId, setGroupId] = React.useState(resolveGroupSelection(DEFAULT_WORKSPACE_VIEW, DEFAULT_GROUP_ID))
  const [keyboardNavOrigin, setKeyboardNavOrigin] = React.useState<KeyboardNavOrigin>(DEFAULT_KEYBOARD_NAV_ORIGIN)
  const [targetKindOrder, setTargetKindOrder] = React.useState<CollectionTargetKind[]>(() => [...DEFAULT_TARGET_KIND_ORDER])
  const [keyboardSelection, setKeyboardSelection] = React.useState<KeyboardGridSelection>(null)
  const [settingsOpen, setSettingsOpen] = React.useState(false)
  const [metadataIntent, setMetadataIntent] = React.useState<MetadataIntent>(null)
  const [containerView, setContainerView] = React.useState<CollectionContainer | null>(null)
  const [contextMenu, setContextMenu] = React.useState<ContextMenuState>(null)

  const clientRef = React.useRef<DirectClient | null>(null)
  const activeCategoryIdRef = React.useRef<CollectionCategoryId>(DEFAULT_VIEW_CATEGORY_ID)
  const docRef = React.useRef<CategoryWorkspaceView>(DEFAULT_WORKSPACE_VIEW)
  const groupIdRef = React.useRef(resolveGroupSelection(DEFAULT_WORKSPACE_VIEW, DEFAULT_GROUP_ID))
  const uiStateRef = React.useRef<FoldersUiState>(DEFAULT_UI_STATE)
  const uiStateSaveSeqRef = React.useRef(0)
  const uiStatePendingSavesRef = React.useRef(0)
  const uiStateSaveQueueRef = React.useRef<Promise<void>>(Promise.resolve())
  const categorySwitchSeqRef = React.useRef(0)
  const pasteQueue = React.useRef({ tail: Promise.resolve(), count: 0 })
  const hoverOpenTimerRef = React.useRef<number | null>(null)
  const hoverOpenTargetIdRef = React.useRef<string | null>(null)
  const dragCancelRef = React.useRef<() => void>(() => {})
  const readyRef = React.useRef(false)

  const subscribeIconCache = React.useCallback(
    (listener: () => void) => (client ? client.onIconCacheChanged(listener) : () => {}),
    [client],
  )
  const getIconCacheSnapshot = React.useCallback(
    () => (client ? client.iconCacheVersion() : 0),
    [client],
  )
  const iconCacheVersion = React.useSyncExternalStore(subscribeIconCache, getIconCacheSnapshot)
  const resolveIconAssetUrl = React.useMemo(
    () => (client ? (assetId: string) => client.iconAssetUrl(assetId) : undefined),
    [client, iconCacheVersion],
  )
  const activeCategory = categoryDefinition(activeCategoryId)
  const requestParams = React.useCallback((params?: Record<string, unknown>) => ({ categoryId: activeCategoryId, ...(params || {}) }), [activeCategoryId])
  const requestParamsForCategory = React.useCallback((categoryId: CollectionCategoryId, params?: Record<string, unknown>) => ({ categoryId, ...(params || {}) }), [])

  const closeContextMenu = React.useCallback(() => setContextMenu(null), [])

  const clearHoverOpenTimer = React.useCallback(() => {
    if (hoverOpenTimerRef.current == null) return
    window.clearTimeout(hoverOpenTimerRef.current)
    hoverOpenTimerRef.current = null
    hoverOpenTargetIdRef.current = null
  }, [])

  const scheduleHoverOpen = React.useCallback((containerId: string, onOpen: () => void) => {
    if (hoverOpenTargetIdRef.current === containerId) return
    clearHoverOpenTimer()
    hoverOpenTargetIdRef.current = containerId
    hoverOpenTimerRef.current = window.setTimeout(() => {
      hoverOpenTimerRef.current = null
      hoverOpenTargetIdRef.current = null
      onOpen()
    }, CONTAINER_HOVER_OPEN_MS)
  }, [clearHoverOpenTimer])

  const refreshWallpaperDeck = React.useCallback(async (nextClient = client) => {
    if (!nextClient) return
    try {
      setWallpaperDeck(await nextClient.request<DesktopWallpaperDeck>('collections.desktop.wallpaper.deck'))
    } catch (e) {
      showToast(errorMessage(e, '加载壁纸预设失败'), 'error')
    }
  }, [client, showToast])

  const updateWallpaperDeckCategory = React.useCallback((workspace: CategoryWorkspaceView) => {
    setWallpaperDeck(current => wallpaperDeckWithWorkspace(current, workspace))
  }, [])

  const persistUIState = React.useCallback((
    patch: UIStatePatch,
    options?: { client?: DirectClient | null; errorFallback?: string; rethrow?: boolean },
  ): Promise<FoldersUiState | null> => {
    const targetClient = options?.client ?? clientRef.current
    const current = uiStateRef.current
    const nextUIState: FoldersUiState = {
      activeCategoryId: patch.activeCategoryId ?? current.activeCategoryId,
      groupIdByCategory: {
        ...current.groupIdByCategory,
        ...(patch.groupSelections || {}),
      },
      keyboardNavOrigin: patch.keyboardNavOrigin ?? current.keyboardNavOrigin,
      targetKindOrder: patch.targetKindOrder ?? current.targetKindOrder,
    }
    uiStateRef.current = nextUIState
    if (!targetClient) return Promise.resolve(null)
    const saveSeq = ++uiStateSaveSeqRef.current
    uiStatePendingSavesRef.current += 1
    const run = async (): Promise<FoldersUiState | null> => {
      try {
        const saved = await targetClient.request<FoldersUiState>('collections.ui-state.save', { uiState: nextUIState })
        if (saveSeq === uiStateSaveSeqRef.current) {
          const normalizedOrigin = normalizeKeyboardNavOrigin(saved.keyboardNavOrigin)
          const normalizedTargetOrder = normalizeTargetKindOrder(saved.targetKindOrder)
          uiStateRef.current = {
            activeCategoryId: saved.activeCategoryId,
            groupIdByCategory: { ...saved.groupIdByCategory },
            keyboardNavOrigin: normalizedOrigin,
            targetKindOrder: normalizedTargetOrder,
          }
          setKeyboardNavOrigin(normalizedOrigin)
          setTargetKindOrder(normalizedTargetOrder)
        }
        return saved
      } catch (e) {
        if (options?.rethrow) throw e
        showToast(errorMessage(e, options?.errorFallback || '保存界面状态失败'), 'error')
        return null
      } finally {
        uiStatePendingSavesRef.current = Math.max(0, uiStatePendingSavesRef.current - 1)
      }
    }
    const pending = uiStateSaveQueueRef.current.then(run, run)
    uiStateSaveQueueRef.current = pending.then(() => undefined, () => undefined)
    return pending
  }, [showToast])

  const applyWorkspace = React.useCallback((nextDoc: CategoryWorkspaceView) => {
    if (nextDoc.id !== activeCategoryIdRef.current) return
    docRef.current = nextDoc
    setDoc(nextDoc)
    setContainerView(view => view ? nextDoc.containers.find(c => c.id === view.id) ?? null : null)
    const serverOrigin = normalizeKeyboardNavOrigin(nextDoc.uiState.keyboardNavOrigin)
    const serverTargetOrder = normalizeTargetKindOrder(nextDoc.uiState.targetKindOrder)
    if (uiStatePendingSavesRef.current === 0) {
      uiStateRef.current = {
        activeCategoryId: activeCategoryIdRef.current,
        groupIdByCategory: { ...nextDoc.uiState.groupIdByCategory },
        keyboardNavOrigin: serverOrigin,
        targetKindOrder: serverTargetOrder,
      }
      setKeyboardNavOrigin(serverOrigin)
      setTargetKindOrder(serverTargetOrder)
    }
    const resolvedGroupId = resolveGroupSelection(nextDoc, groupIdRef.current)
    warmWorkspaceIcons(clientRef.current, nextDoc, resolvedGroupId)
    if (resolvedGroupId !== groupIdRef.current) {
      groupIdRef.current = resolvedGroupId
      setGroupId(resolvedGroupId)
      if (nextDoc.uiState.groupIdByCategory[nextDoc.id] !== resolvedGroupId) {
        void persistUIState(
          { activeCategoryId: activeCategoryIdRef.current, groupSelections: { [nextDoc.id]: resolvedGroupId } },
          { errorFallback: '保存上次分组失败' },
        )
      }
    }
  }, [persistUIState])

  const commitGroupSelection = React.useCallback((resolvedGroupId: string) => {
    setKeyboardSelection(null)
    groupIdRef.current = resolvedGroupId
    warmWorkspaceIcons(clientRef.current, docRef.current, resolvedGroupId)
    setGroupId(resolvedGroupId)
    const categoryId = activeCategoryIdRef.current
    void persistUIState(
      { activeCategoryId: categoryId, groupSelections: { [categoryId]: resolvedGroupId } },
      { errorFallback: '保存上次分组失败' },
    )
  }, [persistUIState])

  const selectGroup = React.useCallback((nextGroupId: string) => {
    if (docRef.current.id !== activeCategoryIdRef.current) return
    commitGroupSelection(resolveGroupSelection(docRef.current, nextGroupId))
  }, [commitGroupSelection])

  const pickImagePath = React.useCallback(() => invoke<string | null>('pick_image_path'), [])
  const readSystemIconDataUrl = React.useCallback((path: string) => invoke<string>('system_icon_data_url', { path }), [])
  const inspectPathTarget = React.useCallback((path: string) => invoke<ClipboardPathInspection>('inspect_path_target', { path }), [])
  const pickTargetPath = React.useCallback((command: string) => invoke<string | null>(command), [])

  const itemEditor = useItemEditor({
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
  })
  const { cancelWebIconDiscovery, setEditing } = itemEditor

  const selectCategory = React.useCallback((categoryId: CollectionCategoryId) => {
    const currentClient = clientRef.current
    if (!currentClient || categoryId === activeCategoryIdRef.current) return
    const previousCategoryId = activeCategoryIdRef.current
    const switchSeq = ++categorySwitchSeqRef.current
    cancelWebIconDiscovery()
    setKeyboardSelection(null)
    setContextMenu(null)
    const outgoingSelection = docRef.current.id === previousCategoryId
      ? { [previousCategoryId]: groupIdRef.current }
      : undefined
    activeCategoryIdRef.current = categoryId
    setActiveCategoryId(categoryId)
    const initialSave = persistUIState(
      { activeCategoryId: categoryId, groupSelections: outgoingSelection },
      { client: currentClient, errorFallback: '保存上次分类失败' },
    )
    void (async () => {
      try {
        const nextDoc = await currentClient.request<CategoryWorkspaceView>('collections.category.get', { categoryId })
        if (switchSeq !== categorySwitchSeqRef.current) return
        const preferredGroupId = uiStateRef.current.groupIdByCategory[categoryId] || nextDoc.uiState.groupIdByCategory[categoryId] || ''
        const resolvedTargetGroupId = resolveGroupSelection(nextDoc, preferredGroupId)
        warmWorkspaceIcons(currentClient, nextDoc, resolvedTargetGroupId)
        docRef.current = nextDoc
        groupIdRef.current = resolvedTargetGroupId
        setDoc(nextDoc)
        setGroupId(resolvedTargetGroupId)
        updateWallpaperDeckCategory(nextDoc)
        setSearch('')
        setEditing(null)
        setContainerView(null)
        setContextMenu(null)
        void refreshWallpaperDeck(currentClient)
        void (async () => {
          const savedInitial = await initialSave
          if (switchSeq !== categorySwitchSeqRef.current) return
          const persistedGroupId = savedInitial?.groupIdByCategory[categoryId] ?? nextDoc.uiState.groupIdByCategory[categoryId]
          if (persistedGroupId !== resolvedTargetGroupId || savedInitial?.activeCategoryId !== categoryId) {
            await persistUIState(
              { activeCategoryId: categoryId, groupSelections: { [categoryId]: resolvedTargetGroupId } },
              { client: currentClient, errorFallback: '保存上次分类失败' },
            )
          }
        })()
      } catch (e) {
        if (switchSeq === categorySwitchSeqRef.current) {
          showToast(errorMessage(e, '切换类别失败'), 'error')
        }
      }
    })()
  }, [cancelWebIconDiscovery, persistUIState, refreshWallpaperDeck, setEditing, showToast, updateWallpaperDeckCategory])

  const saveKeyboardNavOrigin = React.useCallback(async (nextOrigin: KeyboardNavOrigin) => {
    const normalized = normalizeKeyboardNavOrigin(nextOrigin)
    const previousOrigin = normalizeKeyboardNavOrigin(uiStateRef.current.keyboardNavOrigin)
    setKeyboardNavOrigin(normalized)
    setKeyboardSelection(null)
    if (!clientRef.current) return
    try {
      const saved = await persistUIState({ keyboardNavOrigin: normalized }, { rethrow: true })
      if (saved) setKeyboardNavOrigin(normalizeKeyboardNavOrigin(saved.keyboardNavOrigin))
    } catch (e) {
      uiStateRef.current = { ...uiStateRef.current, keyboardNavOrigin: previousOrigin }
      setKeyboardNavOrigin(previousOrigin)
      showToast(errorMessage(e, '保存键盘选中起始位置失败'), 'error')
    }
  }, [persistUIState, showToast])

  const saveTargetKindOrder = React.useCallback(async (nextOrder: CollectionTargetKind[]) => {
    const normalized = normalizeTargetKindOrder(nextOrder)
    const previousOrder = normalizeTargetKindOrder(uiStateRef.current.targetKindOrder)
    setTargetKindOrder(normalized)
    if (!clientRef.current) return
    try {
      const saved = await persistUIState({ targetKindOrder: normalized }, { rethrow: true })
      if (saved) setTargetKindOrder(normalizeTargetKindOrder(saved.targetKindOrder))
    } catch (e) {
      uiStateRef.current = { ...uiStateRef.current, targetKindOrder: previousOrder }
      setTargetKindOrder(previousOrder)
      showToast(errorMessage(e, '保存默认收藏类型顺序失败'), 'error')
    }
  }, [persistUIState, showToast])

  const mutations = useWorkspaceMutations({
    client,
    doc,
    docRef,
    groupId,
    groupIdRef,
    activeCategory,
    activeCategoryIdRef,
    uiStateRef,
    categorySwitchSeqRef,
    containerView,
    setDoc,
    setActiveCategoryId,
    setGroupId,
    setWallpaperDeck,
    setSearch,
    setEditing,
    setContainerView,
    closeContextMenu,
    showToast,
    requestParams,
    requestParamsForCategory,
    applyWorkspace,
    commitGroupSelection,
    updateWallpaperDeckCategory,
    persistUIState,
    warmWorkspaceIcons,
    cancelWebIconDiscovery,
    inspectPathTarget,
    readSystemIconDataUrl,
    pickImagePath,
  })

  const visibleIconLayout = mutations.iconLayoutDraft || doc.desktop.iconLayout
  const desktopMetrics = React.useMemo(() => createFolderGridMetrics(visibleIconLayout), [visibleIconLayout])

  const drag = useUnifiedDesktopDrag({
    doc,
    docRef,
    containerView,
    setContainerView,
    desktopMetrics,
    scheduleHoverOpen,
    clearHoverOpenTimer,
    saveItemContainer: mutations.saveItemContainer,
    placeContainerItems: mutations.placeContainerItems,
    createContainerFromItems: mutations.createContainerFromItems,
    saveDesktopLayouts: mutations.saveDesktopLayouts,
    extractContainerItemToDesktop: mutations.extractContainerItemToDesktop,
  })
  dragCancelRef.current = drag.cancelDrag

  const categorySynced = doc.id === activeCategoryId
  const refreshExternal = React.useCallback((next: CategoryWorkspaceView) => {
    applyWorkspace(next)
    setContextMenu(null)
  }, [applyWorkspace])
  useCollectionChanges(client, activeCategoryId, phase !== 'ready' || !categorySynced || drag.isDragging, refreshExternal)

  const refreshStatus = React.useCallback(async () => {
    if (!isTauriRuntime()) return null
    const next = await invoke<DataDirStatus>('data_dir_status').catch(() => null)
    setStatus(next)
    if (next?.error) toast.put('data-dir', { kind: 'error', message: next.error })
    else toast.clear('data-dir')
    return next
  }, [toast])

  const connect = React.useCallback(async (options?: { restartBackend?: boolean }) => {
    cancelWebIconDiscovery()
    toast.clear('data-dir')
    categorySwitchSeqRef.current += 1
    uiStateSaveSeqRef.current += 1
    uiStatePendingSavesRef.current = 0
    uiStateSaveQueueRef.current = Promise.resolve()
    setLifecycleBusy(true); setError(null); setPhase('starting'); clientRef.current?.close(); clientRef.current = null; setClient(null); setWallpaperDeck(null)
    try {
      if (options?.restartBackend && isTauriRuntime()) await invoke('restart_backend')
      const nextClient = await createDirectClient()
      const health = await nextClient.request<CollectionsHealth>('collections.health')
      if (!health.data.ok) {
        clientRef.current = nextClient; setClient(nextClient); setPhase('data-error'); setError(health.data.error || '数据文件无法迁移到当前版本'); await refreshStatus()
        return
      }
      const initialUIState = await nextClient.request<FoldersUiState>('collections.ui-state.get')
      const initialCategoryId = initialUIState.activeCategoryId
      const initialKeyboardNavOrigin = normalizeKeyboardNavOrigin(initialUIState.keyboardNavOrigin)
      const initialTargetKindOrder = normalizeTargetKindOrder(initialUIState.targetKindOrder)
      const nextDoc = await nextClient.request<CategoryWorkspaceView>('collections.category.get', { categoryId: initialCategoryId })
      const initialGroupId = resolveGroupSelection(nextDoc, initialUIState.groupIdByCategory[initialCategoryId] ?? '')
      warmWorkspaceIcons(nextClient, nextDoc, initialGroupId)
      warmAllCategoryIcons(nextClient)
      clientRef.current = nextClient
      activeCategoryIdRef.current = initialCategoryId
      docRef.current = nextDoc
      groupIdRef.current = initialGroupId
      uiStateRef.current = {
        activeCategoryId: initialCategoryId,
        groupIdByCategory: {
          ...initialUIState.groupIdByCategory,
          [initialCategoryId]: initialGroupId,
        },
        keyboardNavOrigin: initialKeyboardNavOrigin,
        targetKindOrder: initialTargetKindOrder,
      }
      setClient(nextClient); setActiveCategoryId(initialCategoryId); setKeyboardNavOrigin(initialKeyboardNavOrigin); setTargetKindOrder(initialTargetKindOrder); setKeyboardSelection(null); setDoc(nextDoc); setGroupId(initialGroupId); setWallpaperDeck(wallpaperDeckFromWorkspace(nextDoc)); setPhase('ready'); await refreshStatus(); void refreshWallpaperDeck(nextClient)
    } catch (e) {
      setPhase('failed'); setError(errorMessage(e, '启动收藏集后台失败')); await refreshStatus()
    } finally { setLifecycleBusy(false) }
  }, [cancelWebIconDiscovery, refreshStatus, refreshWallpaperDeck, toast])

  function closeSettings() {
    setSettingsOpen(false)
    mutations.setIconLayoutDraft(null)
  }

  function handleCommand(command: string) {
    if (command === 'open-settings') setSettingsOpen(true)
    if (command === 'add-folder') itemEditor.openAdd()
    if (command === 'open-folders') {
      itemEditor.closeItemDialog()
      closeSettings()
      mutations.setGroupEditorOpen(false)
      setContainerView(null)
    }
  }

  React.useEffect(() => {
    if (!readyRef.current) {
      readyRef.current = true
      if (isTauriRuntime()) void invoke('app_ready').catch(() => {})
    }
  }, [])

  React.useEffect(() => {
    let cancelled = false
    void (async () => {
      const [nextLaunchInfo, initialCommand] = await readLaunchContext()
      if (cancelled) return
      setLaunchInfo(nextLaunchInfo); await refreshStatus()
      if (!cancelled) { await connect(); if (initialCommand) handleCommand(initialCommand) }
    })()
    return () => { cancelled = true }
  }, [])

  React.useEffect(() => {
    if (!isTauriRuntime()) return
    let unlisten: (() => void) | null = null
    let cancelled = false
    void listen<{ command?: string }>('fw-app-command', event => {
      const command = String(event.payload?.command || '').trim()
      if (command) handleCommand(command)
    }).then(nextUnlisten => { if (cancelled) nextUnlisten(); else unlisten = nextUnlisten }).catch(() => {})
    return () => { cancelled = true; unlisten?.() }
  }, [])

  React.useEffect(() => () => client?.close(), [client])

  React.useEffect(() => {
    if (!itemEditor.editing || !client) return
    const onPaste = (event: ClipboardEvent) => {
      void (async () => {
        const dataUrl = await clipboardImageDataUrlFromPasteEvent(event)
        if (!dataUrl) return
        event.preventDefault()
        const sessionSeq = itemEditor.itemDialogSessionSeqRef.current
        itemEditor.setItemIconLoading(true)
        try { await itemEditor.importIconDataUrl(dataUrl, '剪贴板图片', sessionSeq) }
        catch (e) { if (sessionSeq === itemEditor.itemDialogSessionSeqRef.current) showToast(errorMessage(e, '粘贴剪贴板图片失败'), 'error') }
        finally { if (sessionSeq === itemEditor.itemDialogSessionSeqRef.current) itemEditor.setItemIconLoading(false) }
      })()
    }
    window.addEventListener('paste', onPaste)
    return () => window.removeEventListener('paste', onPaste)
  }, [client, itemEditor.editing])

  React.useEffect(() => {
    const onPaste = (event: ClipboardEvent) => {
      if (event.defaultPrevented || phase !== 'ready' || !categorySynced || !client) return
      if (metadataIntent || itemEditor.editing || settingsOpen || mutations.groupEditorOpen || mutations.containerEditorOpen || mutations.importDialogOpen || mutations.confirm || containerView || drag.isDragging) return
      if (isInteractiveTarget(event.target)) return
      const text = event.clipboardData?.getData('text/plain') || ''
      if (!text.trim()) return
      event.preventDefault()
      // Serialize local changes, not network requests. Rapid consecutive pastes must all land.
      const queue = pasteQueue.current
      queue.count++
      queue.tail = queue.tail.then(() => mutations.createItemFromClipboardText(text)).finally(() => { queue.count-- })
    }
    window.addEventListener('paste', onPaste)
    return () => window.removeEventListener('paste', onPaste)
  }, [metadataIntent, activeCategoryId, categorySynced, mutations.importDialogOpen, applyWorkspace, cancelWebIconDiscovery, client, mutations.confirm, mutations.containerEditorOpen, containerView, drag.isDragging, doc, itemEditor.editing, mutations.groupEditorOpen, groupId, persistUIState, phase, requestParamsForCategory, settingsOpen, showToast, updateWallpaperDeckCategory])

  React.useEffect(() => {
    const close = () => setContextMenu(null)
    window.addEventListener('resize', close)
    window.addEventListener('scroll', close, true)
    return () => { window.removeEventListener('resize', close); window.removeEventListener('scroll', close, true) }
  }, [])

  React.useEffect(() => () => {
    clearHoverOpenTimer()
    dragCancelRef.current()
  }, [clearHoverOpenTimer])

  async function pickDataDir() {
    setLifecycleBusy(true); setError(null)
    try { const next = await invoke<DataDirStatus | null>('pick_data_dir'); if (next) setStatus(next); await connect() }
    catch (e) { setPhase('failed'); setError(errorMessage(e, '切换数据目录失败')); await refreshStatus() }
    finally { setLifecycleBusy(false) }
  }

  function openDesktopEntry(entry: DesktopGridEntry) {
    if (entry.kind === 'item' && entry.item) void mutations.openItem(entry.item)
    if (entry.kind === 'container' && entry.container) {
      setKeyboardSelection(null)
      setContainerView(entry.container)
      setContextMenu(null)
    }
  }

  function openContainerItemContextMenu(container: CollectionContainer | null, item: CollectionItem, x: number, y: number) {
    if (!container) throw new Error(`container context menu missing container for item: ${item.id}`)
    setContextMenu({ kind: 'container-item', container, item, x, y })
  }

  function openContainerBlankContextMenu(container: CollectionContainer | null, x: number, y: number) {
    if (!container) throw new Error('container blank context menu missing container')
    setContextMenu({ kind: 'container-blank', container, x, y })
  }

  function createItemFromContextMenu(menu: BlankContextMenuState) {
    if (menu.kind === 'container-blank') itemEditor.openAddInContainer(menu.container)
    else itemEditor.openAdd()
  }

  const allDesktopEntries = React.useMemo(() => buildDesktopGridEntries(doc, groupId), [doc, groupId])
  const filteredEntries = React.useMemo(() => filterDesktopGridEntries(doc, allDesktopEntries, groupId, search), [allDesktopEntries, doc, groupId, search])
  const existingGroupTargetSignatures = React.useMemo(
    () => new Set(doc.items.filter(item => item.groupId === groupId).map(item => importTargetSignature(item.target.kind, itemTargetValue(item)))),
    [doc.items, groupId],
  )
  const activeOverlayContainer = drag.hoverOpenedContainer || containerView
  const overlaySoftClosed = drag.isSourceContainerSoftClosed
  const overlayDropTargetActive = Boolean(
    activeOverlayContainer &&
    drag.dragUiState?.target.kind === 'container-cell' &&
    drag.dragUiState.target.containerId === activeOverlayContainer.id &&
    drag.dragUiState.target.isExternalDrop,
  )
  const overlayHiddenItemId = drag.dragUiState?.entity.kind === 'item' &&
    drag.dragUiState.entity.sourceSurface === 'container' &&
    drag.dragUiState.hasExitedSourceContainer &&
    drag.hoverOpenedContainer?.id !== drag.dragUiState.entity.sourceContainerId &&
    activeOverlayContainer?.id === drag.dragUiState.entity.sourceContainerId
    ? drag.dragUiState.entity.item.id
    : undefined
  const selectedGroup = doc.groups.find(group => group.id === groupId)
  const shortcutNavEnabled = phase === 'ready' && categorySynced && !drag.isDragging && !metadataIntent && !mutations.importDialogOpen && !mutations.groupEditorOpen && !mutations.confirm && !settingsOpen && !itemEditor.editing && !mutations.containerEditorOpen
  const gridNavEnabled = shortcutNavEnabled && !contextMenu && !drag.isDragging && !drag.hoverOpenedContainer
  const keyboardNavScopeKey = containerView
    ? `container:${activeCategoryId}:${groupId}:${containerView.id}`
    : `desktop:${activeCategoryId}:${groupId}:${search}`
  const activeKeyboardEntryKey = React.useMemo(() => {
    if (!gridNavEnabled || !keyboardSelection || keyboardSelection.scopeKey !== keyboardNavScopeKey) return null
    if (containerView) {
      return doc.items.some(item => item.containerId === containerView.id && item.id === keyboardSelection.entryKey)
        ? keyboardSelection.entryKey
        : null
    }
    return filteredEntries.some(entry => desktopEntryKey(entry.kind, entry.id) === keyboardSelection.entryKey)
      ? keyboardSelection.entryKey
      : null
  }, [containerView, doc.items, filteredEntries, gridNavEnabled, keyboardNavScopeKey, keyboardSelection])

  useCollectionShortcutNavigation({
    enabled: shortcutNavEnabled,
    groupNavigationEnabled: doc.groups.length > 1,
    workspace: doc,
    activeCategoryId,
    groupId,
    onSelectCategory: selectCategory,
    onSelectGroup: selectGroup,
    gridNavigation: {
      enabled: gridNavEnabled,
      selectedKey: activeKeyboardEntryKey,
      origin: keyboardNavOrigin,
      allowEscapeClear: !containerView,
      getNodes: () => (containerView
        ? drag.latestContainerGridApi(containerView.id)?.getNavNodes() || []
        : drag.desktopGridApiRef.current?.getNavNodes() || []),
      onSelect: key => {
        setKeyboardSelection({ scopeKey: keyboardNavScopeKey, entryKey: key })
        if (containerView) drag.latestContainerGridApi(containerView.id)?.scrollItemIntoView(key)
        else drag.desktopGridApiRef.current?.scrollEntryIntoView(key)
      },
      onActivate: key => {
        setKeyboardSelection(null)
        if (containerView) {
          const item = doc.items.find(current => current.containerId === containerView.id && current.id === key)
          if (item) void mutations.openItem(item)
          return
        }
        const entry = filteredEntries.find(current => desktopEntryKey(current.kind, current.id) === key)
        if (entry) openDesktopEntry(entry)
      },
      onClear: () => setKeyboardSelection(null),
    },
  })

  return (
    <Box
      component="main"
      data-phase={phase}
      onClick={closeContextMenu}
      sx={{
        position: 'relative',
        height: '100vh',
        display: 'flex',
        flexDirection: 'column',
        overflow: 'hidden',
        bgcolor: 'background.default',
      }}
    >
      <DesktopWallpaper activeCategoryId={activeCategoryId} assetUrl={client?.assetUrl} deck={wallpaperDeck} />
      <Box sx={{ position: 'relative', zIndex: 1, minHeight: 0, height: '100%', display: 'flex', flexDirection: 'column' }}>
        <TopBar
          activeCategory={activeCategory}
          activeCategoryId={activeCategoryId}
          categorySynced={categorySynced}
          categories={orderedViewCategoryDefinitions(doc.categoryOrder)}
          doc={doc}
          groupId={groupId}
          launchInfo={launchInfo}
          phase={phase}
          search={search}
          selectedGroup={selectedGroup}
          onCategoryChange={selectCategory}
          onAdd={itemEditor.openAdd}
          onAddContainer={mutations.openAddContainer}
          onOpenImportDialog={() => void mutations.openImportDialog()}
          onMetadata={() => setMetadataIntent({ categoryId: activeCategoryId })}
          onGroupChange={selectGroup}
          onOpenGroupEditor={() => mutations.openGroupEditor(selectedGroup)}
          onOpenSettings={() => setSettingsOpen(true)}
          onSearchChange={value => { setKeyboardSelection(null); setSearch(value) }}
          onStartDragging={() => void appWindow?.startDragging()}
          onMinimize={() => void appWindow?.minimize()}
          onToggleMaximize={() => void appWindow?.toggleMaximize()}
          onHideToTray={() => { if (isTauriRuntime()) void invoke('hide_to_tray') }}
        />

        <AppFeedback
          paused={drag.isDragging}
          error={error}
          phase={phase}
          onDismiss={() => setError(null)}
          onPickDataDir={() => void pickDataDir()}
          onRestart={() => void connect({ restartBackend: true })}
        />

        {client && phase === 'ready' && <MetadataPanel client={client} intent={metadataIntent} onIntent={setMetadataIntent} />}
        <FolderGridCanvas
          category={activeCategory}
          workspace={doc}
          allEntries={allDesktopEntries}
          assetUrl={resolveIconAssetUrl}
          consumeSuppressedClick={drag.consumeSuppressedClick}
          dragUiState={drag.dragUiState}
          iconLayout={visibleIconLayout}
          entries={filteredEntries}
          keyboardSelectedKey={containerView ? null : activeKeyboardEntryKey}
          phase={phase}
          search={search}
          onAdd={itemEditor.openAdd}
          onOpen={openDesktopEntry}
          onContextMenu={setContextMenu}
          onTilePointerDown={drag.handleDesktopTilePointerDown}
          onReady={drag.handleDesktopGridReady}
        />

        <DesktopDragHint dragUiState={drag.dragUiState} />

        {drag.dragUiState ? (
          <DragPortalCard
            activeVisualSurface={drag.dragUiState.activeVisualSurface}
            assetUrl={resolveIconAssetUrl}
            cardRef={drag.portalCardRef}
            containerMetrics={drag.containerMetrics}
            desktopMetrics={desktopMetrics}
            entity={drag.dragUiState.entity}
            latestPositionRef={drag.latestCardPosRef}
            workspace={doc}
          />
        ) : null}

        <CollectionContextMenu
          onMetadata={setMetadataIntent}
          canCreateContainer={Boolean(selectedGroup)}
          canEdit={phase === 'ready' && categorySynced}
          menu={contextMenu}
          groups={doc.groups}
          doc={doc}
          onClose={closeContextMenu}
          onCreateContainer={mutations.openAddContainer}
          onCreateGroup={() => mutations.openGroupEditor()}
          onCreateItem={createItemFromContextMenu}
          onOpen={openDesktopEntry}
          onEdit={itemEditor.openEdit}
          onEditContainer={mutations.openEditContainer}
          onMoveToContainer={(item, containerId) => void mutations.saveItemContainer([item.id], containerId)}
          onCopyToGroup={(item, targetGroupId) => void mutations.copyItemToGroup(item, targetGroupId)}
          onMoveToGroup={(item, targetGroupId) => void mutations.moveItemToGroup(item, targetGroupId)}
          onOpenItem={item => void mutations.openItem(item)}
          onRemoveFromContainer={item => void mutations.saveItemContainer([item.id], '')}
          onDelete={entry => mutations.setConfirm({ kind: entry.kind, id: entry.id, label: entry.name })}
        />

        <ItemDialog
          category={activeCategory}
          doc={doc}
          editing={itemEditor.editing}
          form={itemEditor.form}
          iconLoading={itemEditor.itemIconLoading}
          saving={itemEditor.itemSaving}
          targetKindOrder={targetKindOrder}
          webIconDiscovery={itemEditor.webIconDiscovery.progress}
          assetUrl={resolveIconAssetUrl}
          onChange={itemEditor.updateItemForm}
          onChangeIconDraft={itemEditor.updateFormIconDraft}
          onClose={itemEditor.closeItemDialog}
          onFetchSystemIcon={() => void itemEditor.fetchFormSystemIcon()}
          onFetchWebIcons={() => void itemEditor.fetchFormWebIcons({ automatic: false, delayMs: 0 })}
          onPasteIconImage={() => void itemEditor.pasteFormIconImage()}
          onPickIconImage={() => void itemEditor.pickFormIconImage()}
          onPickTarget={() => void itemEditor.pickItemTarget()}
          onResetIcon={() => itemEditor.updateFormIconDraft(null)}
          onSave={() => void itemEditor.saveItem()}
          onSaveTargetKindOrder={nextOrder => void saveTargetKindOrder(nextOrder)}
          onSelectIconCandidate={itemEditor.selectFormIconCandidate}
          onTargetBlur={itemEditor.handleItemTargetBlur}
        />

        <GroupDialog
          saving={mutations.groupSaving}
          doc={doc}
          editableGroups={doc.groups}
          open={mutations.groupEditorOpen}
          form={mutations.groupForm}
          onChange={mutations.setGroupForm}
          onClose={() => mutations.setGroupEditorOpen(false)}
          onDelete={group => mutations.setConfirm({ kind: 'group', id: group.id, label: group.name })}
          onMoveGroup={groupOrder => void mutations.saveGroupOrder(groupOrder)}
          onNew={() => mutations.setGroupForm(EMPTY_GROUP_FORM)}
          onSave={() => void mutations.saveGroup()}
        />

        <SettingsDialog
          client={client}
          categoryOrderSaving={mutations.categoryOrderSaving}
          lifecycleBusy={lifecycleBusy}
          wallpaperBusy={mutations.wallpaperBusy}
          doc={doc}
          open={settingsOpen}
          status={status}
          iconLayout={visibleIconLayout}
          keyboardNavOrigin={keyboardNavOrigin}
          assetUrl={client?.assetUrl}
          onClearWallpaper={() => void mutations.saveDesktopWallpaper(null)}
          onClose={closeSettings}
          onPickDataDir={() => void pickDataDir()}
          onPickWallpaper={() => void mutations.pickWallpaperImage()}
          onPreviewIconLayout={layout => mutations.setIconLayoutDraft(normalizeDesktopIconLayout(layout))}
          onRemoveWallpaperPreset={id => void mutations.removeDesktopWallpaperPreset(id)}
          onRestart={() => void connect({ restartBackend: true })}
          onSaveCategoryOrder={categoryOrder => void mutations.saveCategoryOrder(categoryOrder)}
          onSaveIconLayout={layout => void mutations.saveDesktopIconLayout(layout)}
          onSaveKeyboardNavOrigin={origin => void saveKeyboardNavOrigin(origin)}
          onSaveWallpaperPresetView={(id, view) => void mutations.saveDesktopWallpaperPresetView(id, view)}
          onSelectWallpaperPreset={id => void mutations.selectDesktopWallpaperPreset(id)}
        />

        <ContainerDialog
          saving={mutations.containerSaving}
          open={mutations.containerEditorOpen}
          form={mutations.containerForm}
          editing={mutations.editingContainer}
          onChange={mutations.setContainerForm}
          onClose={() => { mutations.setContainerEditorOpen(false); mutations.setEditingContainer(null) }}
          onSave={() => void mutations.saveContainer()}
        />

        <ImportItemsDialog
          groupName={selectedGroup?.name ?? ''}
          loading={mutations.importLoading}
          submitting={mutations.importSubmitting}
          candidates={mutations.importCandidates}
          existingTargetSignatures={existingGroupTargetSignatures}
          open={mutations.importDialogOpen}
          selection={mutations.importSelection}
          onChange={mutations.setImportSelection}
          onClose={mutations.closeImportDialog}
          onImport={() => void mutations.importSelectedItems()}
        />

        <ContainerOverlay
          assetUrl={resolveIconAssetUrl}
          closeDisabled={drag.isDragging}
          consumeSuppressedClick={drag.consumeSuppressedClick}
          container={activeOverlayContainer}
          dragUiState={drag.dragUiState}
          dropTargetActive={overlayDropTargetActive}
          doc={doc}
          hiddenItemId={overlayHiddenItemId}
          keyboardSelectedItemId={containerView && !drag.hoverOpenedContainer ? activeKeyboardEntryKey : null}
          shouldIgnoreBackdropClick={drag.shouldIgnoreOverlayBackdropClick}
          onClose={() => { setKeyboardSelection(null); setContainerView(null) }}
          onDismissContextMenu={closeContextMenu}
          onGridReady={drag.handleContainerGridReady}
          onItemPointerDown={drag.handleContainerTilePointerDown}
          onBlankContextMenu={(container, x, y) => openContainerBlankContextMenu(container, x, y)}
          onContextMenu={(item, x, y) => openContainerItemContextMenu(activeOverlayContainer, item, x, y)}
          onOpenItem={item => void mutations.openItem(item)}
          onRemoveItem={item => void mutations.saveItemContainer([item.id], '')}
          onRename={(container, name) => mutations.renameContainer(container, name)}
          softClosed={overlaySoftClosed}
        />

        <ConfirmDialog
          submitting={mutations.confirmSubmitting}
          category={activeCategory}
          confirm={mutations.confirm}
          doc={doc}
          onClose={() => mutations.setConfirm(null)}
          onConfirm={() => {
            if (!mutations.confirm) return
            const item = doc.items.find(current => current.id === mutations.confirm?.id)
            const container = doc.containers.find(current => current.id === mutations.confirm?.id)
            if (mutations.confirm.kind === 'group') void mutations.removeGroup({ id: mutations.confirm.id, name: mutations.confirm.label })
            else if (mutations.confirm.kind === 'container' && container) void mutations.removeContainer(container)
            else if (mutations.confirm.kind === 'item' && item) void mutations.removeItem(item)
            else mutations.setConfirm(null)
          }}
        />
      </Box>
    </Box>
  )
}
