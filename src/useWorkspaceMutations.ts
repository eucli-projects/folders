import * as React from 'react'
import { importSelectionKey, type ImportSelectionState } from './ImportItemsDialog'
import { categoryAllowsTargetKind, categoryDefinition, targetKindDefinition, type CategoryDefinition } from './categoryRegistry'
import {
  parseClipboardTextTarget,
  resolvedClipboardTargetFromPathInspection,
  type ClipboardPathInspection,
  type ResolvedClipboardTextTarget,
} from './clipboardTextTarget'
import { applyContainerItemDesktopExtractionView } from './containerExtractDragState'
import { wallpaperDeckFromWorkspace } from './desktopWallpaperDeck'
import { createDesktopWallpaperPreset, upsertDesktopWallpaperPresetView } from './desktopWallpaperPresets'
import type { ContainerGridPlacement } from './folder-grid/ContainerGridCanvas'
import type { DesktopGridLayoutPatch } from './folder-grid/FolderGridCanvas'
import { normalizeDesktopIconLayout } from './folder-grid/iconLayout'
import { resolveGroupSelection } from './groupSelection'
import type {
  CategoryWorkspace,
  CategoryWorkspaceView,
  CollectionCategoryId,
  CollectionContainer,
  CollectionGroup,
  CollectionItem,
  ConfirmState,
  ContainerFormState,
  DesktopAsset,
  DesktopIcon,
  DesktopIconLayout,
  DesktopWallpaper as DesktopWallpaperState,
  DesktopWallpaperDeck,
  DesktopWallpaperView,
  DirectClient,
  FoldersUiState,
  GroupFormState,
  ImportItemCandidate,
  KeyboardNavOrigin,
} from './types'
import type { CollectionItemFormPayload } from './useItemEditor'
import {
  DEFAULT_GROUP_ID,
  EMPTY_CONTAINER_FORM,
  EMPTY_GROUP_FORM,
  createGroupID,
  createID,
  deriveNameFromTarget,
  errorMessage,
} from './utils'

type CategoryWallpaperEntry = DesktopWallpaperDeck['categories'][number]

export type UIStatePatch = {
  activeCategoryId?: CollectionCategoryId
  groupSelections?: Partial<Record<CollectionCategoryId, string>>
  keyboardNavOrigin?: KeyboardNavOrigin
}

function reorderWallpaperDeckCategories(categories: CategoryWallpaperEntry[], categoryOrder: CollectionCategoryId[]): CategoryWallpaperEntry[] {
  const byId = new Map(categories.map(category => [category.categoryId, category]))
  return categoryOrder.map(categoryId => {
    const category = byId.get(categoryId)
    if (!category) throw new Error(`wallpaper category missing: ${categoryId}`)
    return category
  })
}

type UseWorkspaceMutationsOptions = {
  client: DirectClient | null
  doc: CategoryWorkspaceView
  docRef: React.MutableRefObject<CategoryWorkspaceView>
  groupId: string
  groupIdRef: React.MutableRefObject<string>
  activeCategory: CategoryDefinition
  activeCategoryIdRef: React.MutableRefObject<CollectionCategoryId>
  uiStateRef: React.MutableRefObject<FoldersUiState>
  categorySwitchSeqRef: React.MutableRefObject<number>
  containerView: CollectionContainer | null
  setDoc: React.Dispatch<React.SetStateAction<CategoryWorkspaceView>>
  setActiveCategoryId: React.Dispatch<React.SetStateAction<CollectionCategoryId>>
  setGroupId: React.Dispatch<React.SetStateAction<string>>
  setWallpaperDeck: React.Dispatch<React.SetStateAction<DesktopWallpaperDeck | null>>
  setSearch: React.Dispatch<React.SetStateAction<string>>
  setEditing: React.Dispatch<React.SetStateAction<CollectionItem | null>>
  setContainerView: React.Dispatch<React.SetStateAction<CollectionContainer | null>>
  setContainerDropViewState(next: CollectionContainer | null): void
  closeContextMenu(): void
  showToast(message: string, severity: 'error' | 'warning' | 'success' | 'info'): void
  requestParams(params?: Record<string, unknown>): Record<string, unknown>
  requestParamsForCategory(categoryId: CollectionCategoryId, params?: Record<string, unknown>): Record<string, unknown>
  applyWorkspace(nextDoc: CategoryWorkspaceView): void
  commitGroupSelection(resolvedGroupId: string): void
  updateWallpaperDeckCategory(workspace: CategoryWorkspaceView): void
  persistUIState(patch: UIStatePatch, options?: { client?: DirectClient | null; errorFallback?: string; rethrow?: boolean }): Promise<FoldersUiState | null>
  warmWorkspaceIcons(targetClient: DirectClient | null, workspace: CategoryWorkspace, activeGroupId: string): void
  cancelWebIconDiscovery(): void
  inspectPathTarget(path: string): Promise<ClipboardPathInspection>
  readSystemIconDataUrl(path: string): Promise<string>
  pickImagePath(): Promise<string | null>
}

export function useWorkspaceMutations(options: UseWorkspaceMutationsOptions) {
  const {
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
    setContainerDropViewState,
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
  } = options

  const [groupSaving, setGroupSaving] = React.useState(false)
  const [containerSaving, setContainerSaving] = React.useState(false)
  const [importLoading, setImportLoading] = React.useState(false)
  const [importSubmitting, setImportSubmitting] = React.useState(false)
  const [confirmSubmitting, setConfirmSubmitting] = React.useState(false)
  const [wallpaperBusy, setWallpaperBusy] = React.useState(false)
  const [categoryOrderSaving, setCategoryOrderSaving] = React.useState(false)
  const [groupEditorOpen, setGroupEditorOpen] = React.useState(false)
  const [groupForm, setGroupForm] = React.useState<GroupFormState>(EMPTY_GROUP_FORM)
  const [containerEditorOpen, setContainerEditorOpen] = React.useState(false)
  const [containerForm, setContainerForm] = React.useState<ContainerFormState>(EMPTY_CONTAINER_FORM)
  const [editingContainer, setEditingContainer] = React.useState<CollectionContainer | null>(null)
  const [importDialogOpen, setImportDialogOpen] = React.useState(false)
  const [importCandidates, setImportCandidates] = React.useState<ImportItemCandidate[]>([])
  const [importSelection, setImportSelection] = React.useState<ImportSelectionState>({})
  const [iconLayoutDraft, setIconLayoutDraft] = React.useState<DesktopIconLayout | null>(null)
  const [confirm, setConfirm] = React.useState<ConfirmState>(null)
  const iconLayoutSaveSeqRef = React.useRef(0)
  const importLoadSeqRef = React.useRef(0)

  async function firstClipboardIcon(target: ResolvedClipboardTextTarget): Promise<DesktopIcon> {
    if (!client) throw new Error('后台未连接，无法保存图标')
    const dataUrl = await readSystemIconDataUrl(target.target)
    const asset = await client.request<DesktopAsset>('collections.assets.import', { kind: 'icon', dataUrl })
    return { kind: 'image', assetId: asset.id }
  }

  async function autoApplyClipboardItemIcon(categoryId: CollectionCategoryId, itemId: string, target: ResolvedClipboardTextTarget): Promise<{ doc: CategoryWorkspaceView | null; warning?: string }> {
    if (!client) return { doc: null, warning: '后台未连接，无法保存图标' }
    try {
      const icon = await firstClipboardIcon(target)
      return { doc: await client.request<CategoryWorkspaceView>('collections.icon.save', requestParamsForCategory(categoryId, { id: itemId, icon })) }
    } catch (e) {
      return { doc: null, warning: `自动图标获取失败：${errorMessage(e, '未知错误')}` }
    }
  }

  async function createResolvedClipboardItem(target: ResolvedClipboardTextTarget): Promise<{ categoryId: CollectionCategoryId; itemId: string; warnings: string[] }> {
    if (!client) throw new Error('后台未连接，无法创建图标')
    const targetKindDef = targetKindDefinition(target.categoryId)
    const targetError = targetKindDef.validateTarget(target.target)
    if (targetError) throw new Error(targetError)

    const currentCategoryId = activeCategoryIdRef.current
    const destCategoryId: CollectionCategoryId = categoryAllowsTargetKind(currentCategoryId, target.categoryId)
      ? currentCategoryId
      : target.categoryId
    const destCategory = categoryDefinition(destCategoryId)

    const targetDoc = currentCategoryId === destCategoryId
      ? docRef.current
      : await client.request<CategoryWorkspaceView>('collections.category.get', requestParamsForCategory(destCategoryId))
    const selectionSnapshot: Partial<Record<CollectionCategoryId, string>> = {
      ...uiStateRef.current.groupIdByCategory,
      ...(docRef.current.id === currentCategoryId ? { [currentCategoryId]: groupIdRef.current } : {}),
    }
    const targetGroupId = resolveGroupSelection(targetDoc, selectionSnapshot[destCategoryId] ?? targetDoc.uiState.groupIdByCategory[destCategoryId] ?? DEFAULT_GROUP_ID)
    if (!targetGroupId) throw new Error(`请先创建${destCategory.label}分组，再粘贴创建图标`)

    const now = Date.now()
    const itemId = createID()
    const item: CollectionItemFormPayload = {
      id: itemId,
      name: target.categoryId === 'url' ? '' : target.name.trim() || deriveNameFromTarget(target.target),
      target: targetKindDef.buildTarget(target.target),
      groupId: targetGroupId,
      pageOrder: 0,
      createdAt: new Date(now).toISOString(),
      updatedAt: new Date(now).toISOString(),
      createdAtMs: now,
      updatedAtMs: now,
      icon: null,
    }
    const nextDoc = await client.request<CategoryWorkspaceView>('collections.items.add', requestParamsForCategory(destCategoryId, { item }))

    if (destCategoryId === currentCategoryId) {
      applyWorkspace(nextDoc)
      cancelWebIconDiscovery()
      return { categoryId: destCategoryId, itemId, warnings: [] }
    }

    categorySwitchSeqRef.current += 1
    activeCategoryIdRef.current = destCategoryId
    docRef.current = nextDoc
    groupIdRef.current = targetGroupId
    warmWorkspaceIcons(client, nextDoc, targetGroupId)
    setActiveCategoryId(destCategoryId)
    setGroupId(targetGroupId)
    setDoc(nextDoc)
    updateWallpaperDeckCategory(nextDoc)
    setSearch('')
    setEditing(null)
    setContainerView(null)
    setContainerDropViewState(null)
    cancelWebIconDiscovery()
    const warnings: string[] = []
    try {
      await persistUIState(
        {
          activeCategoryId: destCategoryId,
          groupSelections: {
            ...selectionSnapshot,
            [destCategoryId]: targetGroupId,
          },
        },
        { rethrow: true },
      )
    } catch (e) {
      warnings.push(errorMessage(e, '保存上次分类失败'))
    }

    return { categoryId: destCategoryId, itemId, warnings }
  }

  async function createItemFromClipboardText(text: string) {
    if (!client) return
    const parsed = parseClipboardTextTarget(text)
    if (!parsed) {
      showToast('不支持此粘贴内容：仅支持 http/https 网址、真实文件夹路径、真实文件路径', 'warning')
      return
    }

    closeContextMenu()
    try {
      const resolved = parsed.kind === 'path'
        ? resolvedClipboardTargetFromPathInspection(await inspectPathTarget(parsed.target))
        : parsed
      const created = await createResolvedClipboardItem(resolved)
      if (resolved.categoryId === 'url') {
        if (created.warnings.length) showToast(created.warnings.join('；'), 'warning')
        return
      }
      const itemLabel = targetKindDefinition(resolved.categoryId).singularLabel
      if (created.warnings.length) {
        showToast(`已创建${itemLabel}：${resolved.name}；${created.warnings.join('；')}`, 'warning')
      } else {
        showToast(`已创建${itemLabel}：${resolved.name}`, 'success')
      }
      void autoApplyClipboardItemIcon(created.categoryId, created.itemId, resolved).then(iconResult => {
        if (iconResult.doc) applyWorkspace(iconResult.doc)
        else if (iconResult.warning) showToast(`${resolved.name}：${iconResult.warning}`, 'warning')
      })
    } catch (e) {
      showToast(errorMessage(e, '粘贴内容不支持创建图标'), 'warning')
    }
  }

  async function removeItem(item: CollectionItem) {
    if (!client) return
    setConfirmSubmitting(true)
    try {
      applyWorkspace(await client.request<CategoryWorkspaceView>('collections.items.remove', requestParams({ id: item.id })))
      setConfirm(null)
      closeContextMenu()
    } catch (e) {
      showToast(errorMessage(e, `删除${activeCategory.singularLabel}失败`), 'error')
    } finally {
      setConfirmSubmitting(false)
    }
  }

  async function openItem(item: CollectionItem) {
    if (!client) return
    closeContextMenu()
    const itemTargetKind = targetKindDefinition(item.target.kind)
    try {
      await client.request('collections.items.open', requestParams({ id: item.id }))
    } catch (e) {
      showToast(errorMessage(e, itemTargetKind.openError), 'error')
    }
  }

  async function moveItemToGroup(item: CollectionItem, targetGroupId: string) {
    if (!client || item.groupId === targetGroupId) return
    closeContextMenu()
    try {
      applyWorkspace(await client.request<CategoryWorkspaceView>('collections.items.move-to-group', requestParams({ id: item.id, groupId: targetGroupId })))
    } catch (e) {
      showToast(errorMessage(e, '移动到分组失败'), 'error')
    }
  }

  async function copyItemToGroup(item: CollectionItem, targetGroupId: string) {
    if (!client || item.groupId === targetGroupId) return
    closeContextMenu()
    try {
      applyWorkspace(await client.request<CategoryWorkspaceView>('collections.items.copy-to-group', requestParams({ id: item.id, groupId: targetGroupId })))
    } catch (e) {
      showToast(errorMessage(e, '复制到分组失败'), 'error')
    }
  }

  async function saveItemContainer(ids: string[], containerId: string) {
    if (!client || !ids.length) return
    closeContextMenu()
    try {
      applyWorkspace(await client.request<CategoryWorkspaceView>('collections.items.container.save', requestParams({ ids, containerId })))
    } catch (e) {
      showToast(errorMessage(e, '移动到收纳夹失败'), 'error')
    }
  }

  async function createContainerFromItems(sourceItemId: string, targetItemId: string, layout: NonNullable<CollectionItem['layout']>) {
    if (!client) return
    try {
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.containers.create-from-items', requestParams({ sourceItemId, targetItemId, layout }))
      applyWorkspace(nextDoc)
      const movedItem = nextDoc.items.find(item => item.id === sourceItemId)
      const nextContainer = movedItem?.containerId ? nextDoc.containers.find(container => container.id === movedItem.containerId) : null
      setContainerDropViewState(null)
      if (nextContainer) setContainerView(nextContainer)
    } catch (e) {
      showToast(errorMessage(e, '自动创建收纳夹失败'), 'error')
    }
  }

  async function placeContainerItems(containerId: string, movedId: string | null, placements: ContainerGridPlacement[]) {
    if (!client || !placements.length) return
    const previousDoc = docRef.current
    const optimisticDoc: CategoryWorkspaceView = {
      ...previousDoc,
      items: previousDoc.items.map(item => {
        const placement = placements.find(currentPlacement => currentPlacement.id === item.id)
        if (!placement && item.id !== movedId) return item
        return {
          ...item,
          containerId: item.id === movedId ? containerId : item.containerId,
          containerLayout: placement?.layout ?? item.containerLayout,
        }
      }),
    }
    docRef.current = optimisticDoc
    setDoc(optimisticDoc)
    try {
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.container.items.place', requestParams({ containerId, movedId: movedId || undefined, items: placements }))
      applyWorkspace(nextDoc)
    } catch (e) {
      docRef.current = previousDoc
      setDoc(previousDoc)
      showToast(errorMessage(e, '保存收纳夹布局失败'), 'error')
    }
  }

  async function saveDesktopLayouts(patches: DesktopGridLayoutPatch[]) {
    if (!client || patches.length === 0) return
    const previousDoc = docRef.current
    const optimisticDoc: CategoryWorkspaceView = {
      ...previousDoc,
      items: previousDoc.items.map(item => {
        const patch = patches.find(currentPatch => currentPatch.kind === 'item' && currentPatch.id === item.id)
        return patch ? { ...item, layout: patch.layout } : item
      }),
      containers: previousDoc.containers.map(container => {
        const patch = patches.find(currentPatch => currentPatch.kind === 'container' && currentPatch.id === container.id)
        return patch ? { ...container, layout: patch.layout } : container
      }),
    }
    docRef.current = optimisticDoc
    setDoc(optimisticDoc)
    try {
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.desktop.layout.save', requestParams({ groupId, items: patches }))
      applyWorkspace(nextDoc)
    } catch (e) {
      docRef.current = previousDoc
      setDoc(previousDoc)
      showToast(errorMessage(e, '保存桌面布局失败'), 'error')
    }
  }

  async function extractContainerItemToDesktop(containerId: string, itemId: string, patches: DesktopGridLayoutPatch[]) {
    if (!client || patches.length === 0) return
    const previousDoc = docRef.current
    const previousContainerView = containerView
    let optimisticDoc: CategoryWorkspaceView
    try {
      optimisticDoc = applyContainerItemDesktopExtractionView(previousDoc, containerId, itemId, patches)
    } catch (e) {
      showToast(errorMessage(e, '移出到桌面失败'), 'error')
      return
    }
    setContainerDropViewState(null)
    setContainerView(null)
    docRef.current = optimisticDoc
    setDoc(optimisticDoc)
    try {
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.container.item.extract-to-desktop', requestParams({ containerId, itemId, items: patches }))
      applyWorkspace(nextDoc)
    } catch (e) {
      docRef.current = previousDoc
      setDoc(previousDoc)
      setContainerView(previousContainerView)
      showToast(errorMessage(e, '移出到桌面失败'), 'error')
    }
  }

  function openGroupEditor(group?: CollectionGroup) {
    setGroupForm(group ? { id: group.id, name: group.name } : EMPTY_GROUP_FORM)
    setGroupEditorOpen(true)
  }

  async function saveGroup() {
    if (!client) return
    const name = groupForm.name.trim()
    if (!name) { showToast('分组名称不能为空', 'error'); return }
    const id = groupForm.id || createGroupID()
    setGroupSaving(true)
    try {
      const method = groupForm.id ? 'collections.groups.update' : 'collections.groups.add'
      applyWorkspace(await client.request<CategoryWorkspaceView>(method, requestParams({ group: { id, name } })))
      setGroupEditorOpen(false)
    } catch (e) {
      showToast(errorMessage(e, '保存分组失败'), 'error')
    } finally {
      setGroupSaving(false)
    }
  }

  async function removeGroup(group: CollectionGroup) {
    if (!client) return
    setConfirmSubmitting(true)
    try {
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.groups.remove', requestParams({ id: group.id }))
      applyWorkspace(nextDoc)
      setConfirm(null)
      setGroupEditorOpen(false)
      if (groupId === group.id) commitGroupSelection(resolveGroupSelection(nextDoc, ''))
    } catch (e) {
      showToast(errorMessage(e, '删除分组失败'), 'error')
    } finally {
      setConfirmSubmitting(false)
    }
  }

  async function saveGroupOrder(groupOrder: string[]) {
    if (!client) return
    setGroupSaving(true)
    try {
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.groups.order.save', requestParams({ groupOrder }))
      applyWorkspace(nextDoc)
      commitGroupSelection(resolveGroupSelection(nextDoc, groupId))
    } catch (e) {
      showToast(errorMessage(e, '保存分组顺序失败'), 'error')
    } finally {
      setGroupSaving(false)
    }
  }

  function openAddContainer() {
    if (!resolveGroupSelection(doc, groupId)) { showToast('请先创建分组，再添加收纳夹', 'error'); return }
    setEditingContainer(null)
    setContainerForm({ ...EMPTY_CONTAINER_FORM })
    setContainerEditorOpen(true)
  }

  function openEditContainer(container: CollectionContainer) {
    setEditingContainer(container)
    setContainerForm({ id: container.id, name: container.name })
    setContainerEditorOpen(true)
    closeContextMenu()
  }

  async function saveContainer() {
    if (!client) return
    const name = containerForm.name.trim()
    if (!name) { showToast('收纳夹名称不能为空', 'error'); return }
    setContainerSaving(true)
    try {
      const id = editingContainer?.id || createID()
      const now = Date.now()
      const nowText = new Date(now).toISOString()
      const targetGroupId = editingContainer?.groupId || resolveGroupSelection(doc, groupId)
      if (!targetGroupId) { showToast('请先创建分组，再添加收纳夹', 'error'); return }
      const payload: CollectionContainer = {
        id,
        name,
        groupId: targetGroupId,
        pageOrder: editingContainer?.pageOrder || 0,
        createdAt: editingContainer?.createdAt || nowText,
        updatedAt: nowText,
        createdAtMs: editingContainer?.createdAtMs || now,
        updatedAtMs: now,
        layout: editingContainer?.layout,
      }
      const nextDoc = await client.request<CategoryWorkspaceView>(editingContainer ? 'collections.containers.update' : 'collections.containers.add', requestParams({ container: payload }))
      applyWorkspace(nextDoc)
      setContainerEditorOpen(false)
      setEditingContainer(null)
    } catch (e) {
      showToast(errorMessage(e, '保存收纳夹失败'), 'error')
    } finally {
      setContainerSaving(false)
    }
  }

  async function renameContainer(container: CollectionContainer, name: string) {
    if (!client) throw new Error('后台未连接，无法重命名收纳夹')
    const nextName = name.trim()
    if (!nextName) throw new Error('收纳夹名称不能为空')
    if (nextName === container.name) return
    try {
      const now = Date.now()
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.containers.update', requestParams({
        container: {
          ...container,
          name: nextName,
          updatedAt: new Date(now).toISOString(),
          updatedAtMs: now,
        },
      }))
      applyWorkspace(nextDoc)
    } catch (e) {
      const message = errorMessage(e, '重命名收纳夹失败')
      showToast(message, 'error')
      throw new Error(message)
    }
  }

  async function removeContainer(container: CollectionContainer) {
    if (!client) return
    setConfirmSubmitting(true)
    try {
      applyWorkspace(await client.request<CategoryWorkspaceView>('collections.containers.remove', requestParams({ id: container.id })))
      setConfirm(null)
      setContainerView(null)
      closeContextMenu()
    } catch (e) {
      showToast(errorMessage(e, '删除收纳夹失败'), 'error')
    } finally {
      setConfirmSubmitting(false)
    }
  }

  async function saveDesktopWallpaper(wallpaper: DesktopWallpaperState | null) {
    if (!client) return
    setWallpaperBusy(true)
    try {
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.desktop.wallpaper.save', requestParams({ wallpaper }))
      applyWorkspace(nextDoc)
      updateWallpaperDeckCategory(nextDoc)
    } catch (e) {
      showToast(errorMessage(e, '保存壁纸失败'), 'error')
    } finally {
      setWallpaperBusy(false)
    }
  }

  async function selectDesktopWallpaperPreset(presetId: string) {
    if (!doc.desktop.wallpaper || doc.desktop.wallpaper.activeId === presetId) return
    await saveDesktopWallpaper({ ...doc.desktop.wallpaper, activeId: presetId })
  }

  async function removeDesktopWallpaperPreset(presetId: string) {
    const wallpaper = doc.desktop.wallpaper
    if (!wallpaper) return
    const presets = wallpaper.presets.filter(preset => preset.id !== presetId)
    const activeId = wallpaper.activeId === presetId ? presets[0]?.id || '' : wallpaper.activeId
    await saveDesktopWallpaper(presets.length ? { activeId, presets } : null)
  }

  async function saveDesktopWallpaperPresetView(presetId: string, view: DesktopWallpaperView) {
    const wallpaper = doc.desktop.wallpaper
    if (!wallpaper) return
    await saveDesktopWallpaper(upsertDesktopWallpaperPresetView(wallpaper, presetId, view))
  }

  async function saveDesktopIconLayout(iconLayout: DesktopIconLayout) {
    if (!client) return
    const saveSeq = ++iconLayoutSaveSeqRef.current
    try {
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.desktop.icon-layout.save', requestParams({ iconLayout: normalizeDesktopIconLayout(iconLayout) }))
      if (saveSeq !== iconLayoutSaveSeqRef.current) return
      applyWorkspace(nextDoc)
      setIconLayoutDraft(nextDoc.desktop.iconLayout)
    } catch (e) {
      if (saveSeq === iconLayoutSaveSeqRef.current) {
        setIconLayoutDraft(null)
        showToast(errorMessage(e, '保存图标布局失败'), 'error')
      }
    }
  }

  async function saveCategoryOrder(categoryOrder: CollectionCategoryId[]) {
    if (!client) return
    setCategoryOrderSaving(true)
    try {
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.category-order.save', requestParams({ categoryOrder }))
      applyWorkspace(nextDoc)
      setWallpaperDeck(current => current ? { ...current, schemaVersion: nextDoc.schemaVersion, dataVersion: nextDoc.dataVersion, categories: reorderWallpaperDeckCategories(current.categories, nextDoc.categoryOrder) } : wallpaperDeckFromWorkspace(nextDoc))
    } catch (e) {
      showToast(errorMessage(e, '保存分类顺序失败'), 'error')
    } finally {
      setCategoryOrderSaving(false)
    }
  }

  async function openImportDialog() {
    if (!client) return
    const loadSeq = ++importLoadSeqRef.current
    setImportCandidates([])
    setImportSelection({})
    setImportLoading(true)
    setImportDialogOpen(true)
    try {
      const candidates = await client.request<ImportItemCandidate[]>('collections.items.import-candidates')
      if (loadSeq !== importLoadSeqRef.current) return
      setImportCandidates(candidates)
    } catch (e) {
      if (loadSeq === importLoadSeqRef.current) {
        setImportDialogOpen(false)
        showToast(errorMessage(e, '加载可选图标失败'), 'error')
      }
    } finally {
      if (loadSeq === importLoadSeqRef.current) setImportLoading(false)
    }
  }

  function closeImportDialog() {
    importLoadSeqRef.current += 1
    setImportLoading(false)
    setImportDialogOpen(false)
  }

  async function importSelectedItems() {
    if (!client) return
    const items = importCandidates
      .filter(candidate => importSelection[importSelectionKey(candidate.categoryId, candidate.item.id)])
      .map(candidate => ({ categoryId: candidate.categoryId, itemId: candidate.item.id }))
    if (!items.length) return
    setImportSubmitting(true)
    try {
      applyWorkspace(await client.request<CategoryWorkspaceView>('collections.items.import', requestParams({ groupId, items })))
      setImportDialogOpen(false)
    } catch (e) {
      showToast(errorMessage(e, '导入图标失败'), 'error')
    } finally {
      setImportSubmitting(false)
    }
  }

  async function pickWallpaperImage() {
    if (!client) return
    setWallpaperBusy(true)
    try {
      const sourcePath = await pickImagePath()
      if (!sourcePath) return
      const asset = await client.request<DesktopAsset>('collections.assets.import', { kind: 'wallpaper', sourcePath })
      const preset = createDesktopWallpaperPreset({ id: createID(), name: deriveNameFromTarget(sourcePath), assetId: asset.id })
      const presets = [...(doc.desktop.wallpaper?.presets || []), preset]
      const nextDoc = await client.request<CategoryWorkspaceView>('collections.desktop.wallpaper.save', requestParams({ wallpaper: { activeId: preset.id, presets } }))
      applyWorkspace(nextDoc)
      updateWallpaperDeckCategory(nextDoc)
    } catch (e) {
      showToast(errorMessage(e, '导入壁纸失败'), 'error')
    } finally {
      setWallpaperBusy(false)
    }
  }

  return {
    groupSaving,
    containerSaving,
    importLoading,
    importSubmitting,
    confirmSubmitting,
    wallpaperBusy,
    categoryOrderSaving,
    groupEditorOpen,
    setGroupEditorOpen,
    groupForm,
    setGroupForm,
    containerEditorOpen,
    setContainerEditorOpen,
    containerForm,
    setContainerForm,
    editingContainer,
    setEditingContainer,
    importDialogOpen,
    importCandidates,
    importSelection,
    setImportSelection,
    iconLayoutDraft,
    setIconLayoutDraft,
    confirm,
    setConfirm,
    createItemFromClipboardText,
    removeItem,
    openItem,
    moveItemToGroup,
    copyItemToGroup,
    saveItemContainer,
    createContainerFromItems,
    placeContainerItems,
    saveDesktopLayouts,
    extractContainerItemToDesktop,
    openGroupEditor,
    saveGroup,
    removeGroup,
    saveGroupOrder,
    openAddContainer,
    openEditContainer,
    saveContainer,
    renameContainer,
    removeContainer,
    saveDesktopWallpaper,
    selectDesktopWallpaperPreset,
    removeDesktopWallpaperPreset,
    saveDesktopWallpaperPresetView,
    saveDesktopIconLayout,
    saveCategoryOrder,
    openImportDialog,
    closeImportDialog,
    importSelectedItems,
    pickWallpaperImage,
  }
}
