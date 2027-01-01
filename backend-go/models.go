package main

import (
	"encoding/json"
)

type collectionGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type collectionTarget struct {
	Kind string `json:"kind"`
	Path string `json:"path,omitempty"`
	URL  string `json:"url,omitempty"`
}

type collectionItem struct {
	WebNameSource   string            `json:"webNameSource,omitempty"`
	WebIconSource   string            `json:"webIconSource,omitempty"`
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Target          collectionTarget  `json:"target"`
	GroupID         string            `json:"groupId"`
	PageOrder       int64             `json:"pageOrder"`
	ContainerID     string            `json:"containerId,omitempty"`
	CreatedAt       string            `json:"createdAt"`
	UpdatedAt       string            `json:"updatedAt"`
	CreatedAtMS     int64             `json:"createdAtMs"`
	UpdatedAtMS     int64             `json:"updatedAtMs"`
	Layout          *folderGridLayout `json:"layout,omitempty"`
	ContainerLayout *folderGridLayout `json:"containerLayout,omitempty"`
	Icon            *desktopIcon      `json:"icon,omitempty"`
}

type collectionItemInput struct {
	NameSet         bool              `json:"-"`
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Target          collectionTarget  `json:"target"`
	GroupID         string            `json:"groupId"`
	PageOrder       int64             `json:"pageOrder"`
	ContainerID     string            `json:"containerId,omitempty"`
	CreatedAt       string            `json:"createdAt"`
	UpdatedAt       string            `json:"updatedAt"`
	CreatedAtMS     int64             `json:"createdAtMs"`
	UpdatedAtMS     int64             `json:"updatedAtMs"`
	Layout          *folderGridLayout `json:"layout,omitempty"`
	ContainerLayout *folderGridLayout `json:"containerLayout,omitempty"`
	Icon            *desktopIcon      `json:"icon"`
	IconSet         bool              `json:"-"`
}

func (input *collectionItemInput) UnmarshalJSON(payload []byte) error {
	type alias collectionItemInput
	var raw alias
	if err := json.Unmarshal(payload, &raw); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return err
	}
	_, raw.IconSet = fields["icon"]
	_, raw.NameSet = fields["name"]
	*input = collectionItemInput(raw)
	return nil
}

func (input collectionItemInput) collectionItem() collectionItem {
	return collectionItem{
		ID:              input.ID,
		Name:            input.Name,
		Target:          input.Target,
		GroupID:         input.GroupID,
		PageOrder:       input.PageOrder,
		ContainerID:     input.ContainerID,
		CreatedAt:       input.CreatedAt,
		UpdatedAt:       input.UpdatedAt,
		CreatedAtMS:     input.CreatedAtMS,
		UpdatedAtMS:     input.UpdatedAtMS,
		Layout:          input.Layout,
		ContainerLayout: input.ContainerLayout,
		Icon:            input.Icon,
	}
}

type folderGridLayout struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type desktopLayoutPatch struct {
	Kind   string           `json:"kind"`
	ID     string           `json:"id"`
	Layout folderGridLayout `json:"layout"`
}

type desktopLayoutSavePayload struct {
	GroupID string               `json:"groupId"`
	Items   []desktopLayoutPatch `json:"items"`
}

type containerLayoutPatch struct {
	ID     string           `json:"id"`
	Layout folderGridLayout `json:"layout"`
}

type containerItemsPlacement struct {
	ContainerID string                 `json:"containerId"`
	MovedID     string                 `json:"movedId,omitempty"`
	Items       []containerLayoutPatch `json:"items"`
}

type createContainerFromItemsPayload struct {
	SourceItemID string           `json:"sourceItemId"`
	TargetItemID string           `json:"targetItemId"`
	Layout       folderGridLayout `json:"layout"`
}

type extractContainerItemToDesktopPayload struct {
	ContainerID string               `json:"containerId"`
	ItemID      string               `json:"itemId"`
	Items       []desktopLayoutPatch `json:"items"`
}

type desktopIcon struct {
	Kind    string `json:"kind"`
	Color   string `json:"color,omitempty"`
	AssetID string `json:"assetId,omitempty"`
}

type desktopContainer struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	GroupID     string            `json:"groupId"`
	PageOrder   int64             `json:"pageOrder"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
	CreatedAtMS int64             `json:"createdAtMs"`
	UpdatedAtMS int64             `json:"updatedAtMs"`
	Layout      *folderGridLayout `json:"layout,omitempty"`
}

type desktopWallpaper struct {
	ActiveID string                   `json:"activeId"`
	Presets  []desktopWallpaperPreset `json:"presets"`
}

type desktopWallpaperPreset struct {
	ID      string               `json:"id"`
	Name    string               `json:"name"`
	AssetID string               `json:"assetId"`
	View    desktopWallpaperView `json:"view"`
}

type desktopWallpaperView struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Scale float64 `json:"scale"`
}

type desktopIconLayout struct {
	RowGap    int     `json:"rowGap"`
	ColumnGap int     `json:"columnGap"`
	IconScale float64 `json:"iconScale"`
}

type desktopIconLayoutInput struct {
	RowGap    *int     `json:"rowGap"`
	ColumnGap *int     `json:"columnGap"`
	IconScale *float64 `json:"iconScale"`
}

type desktopState struct {
	Wallpaper  *desktopWallpaper `json:"wallpaper,omitempty"`
	IconLayout desktopIconLayout `json:"iconLayout"`
}

type desktopStateInput struct {
	Wallpaper  *desktopWallpaper       `json:"wallpaper,omitempty"`
	IconLayout *desktopIconLayoutInput `json:"iconLayout"`
}

type foldersUIState struct {
	ActiveCategoryID  string            `json:"activeCategoryId"`
	GroupIDByCategory map[string]string `json:"groupIdByCategory"`
	KeyboardNavOrigin string            `json:"keyboardNavOrigin,omitempty"`
	TargetKindOrder   []string          `json:"targetKindOrder,omitempty"`
}

type foldersUIStateInput struct {
	ActiveCategoryID  *string            `json:"activeCategoryId"`
	GroupIDByCategory *map[string]string `json:"groupIdByCategory"`
	KeyboardNavOrigin *string            `json:"keyboardNavOrigin"`
	TargetKindOrder   *[]string          `json:"targetKindOrder"`
}

type categoryWorkspace struct {
	ID         string             `json:"id"`
	Groups     []collectionGroup  `json:"groups"`
	Items      []collectionItem   `json:"items"`
	Containers []desktopContainer `json:"containers"`
	Desktop    desktopState       `json:"desktop"`
}

type categoryWorkspaceInput struct {
	ID         *string             `json:"id"`
	Groups     *[]collectionGroup  `json:"groups"`
	Items      *[]collectionItem   `json:"items"`
	Containers *[]desktopContainer `json:"containers"`
	Desktop    *desktopStateInput  `json:"desktop"`
}

type collectionsDoc struct {
	SchemaVersion    int                 `json:"schemaVersion"`
	DataVersion      int                 `json:"dataVersion"`
	ActiveCategoryID string              `json:"activeCategoryId"`
	CategoryOrder    []string            `json:"categoryOrder"`
	Categories       []categoryWorkspace `json:"categories"`
	UIState          foldersUIState      `json:"uiState"`
	UpdatedAt        string              `json:"updatedAt"`

	Groups     []collectionGroup  `json:"-"`
	Items      []collectionItem   `json:"-"`
	Containers []desktopContainer `json:"-"`
	Desktop    desktopState       `json:"-"`
}

type collectionsDocInput struct {
	SchemaVersion    *int                      `json:"schemaVersion"`
	DataVersion      *int                      `json:"dataVersion"`
	ActiveCategoryID *string                   `json:"activeCategoryId"`
	CategoryOrder    *[]string                 `json:"categoryOrder"`
	Categories       *[]categoryWorkspaceInput `json:"categories"`
	UIState          *foldersUIStateInput      `json:"uiState"`
	UpdatedAt        *string                   `json:"updatedAt"`
}

type categoryWorkspaceView struct {
	SchemaVersion int                `json:"schemaVersion"`
	DataVersion   int                `json:"dataVersion"`
	CategoryOrder []string           `json:"categoryOrder"`
	ID            string             `json:"id"`
	Groups        []collectionGroup  `json:"groups"`
	Items         []collectionItem   `json:"items"`
	Containers    []desktopContainer `json:"containers"`
	Desktop       desktopState       `json:"desktop"`
	UIState       foldersUIState     `json:"uiState"`
}

type categoryDesktopWallpaper struct {
	CategoryID string            `json:"categoryId"`
	Wallpaper  *desktopWallpaper `json:"wallpaper,omitempty"`
}

type desktopWallpaperDeck struct {
	SchemaVersion int                        `json:"schemaVersion"`
	DataVersion   int                        `json:"dataVersion"`
	Categories    []categoryDesktopWallpaper `json:"categories"`
}

type categoryPayload struct {
	CategoryID string `json:"categoryId"`
}

type categoryOrderPayload struct {
	CategoryID    string   `json:"categoryId,omitempty"`
	CategoryOrder []string `json:"categoryOrder"`
}

type uiStatePayload struct {
	UIState foldersUIState `json:"uiState"`
}

type itemPayload struct {
	CategoryID string              `json:"categoryId"`
	Item       collectionItemInput `json:"item"`
}

type itemIconPayload struct {
	CategoryID string       `json:"categoryId"`
	ID         string       `json:"id"`
	Icon       *desktopIcon `json:"icon"`
}

type containerPayload struct {
	CategoryID string           `json:"categoryId"`
	Container  desktopContainer `json:"container"`
}

type removePayload struct {
	CategoryID string `json:"categoryId"`
	ID         string `json:"id"`
}

type groupPayload struct {
	CategoryID string          `json:"categoryId"`
	Group      collectionGroup `json:"group"`
}

type groupOrderPayload struct {
	CategoryID string   `json:"categoryId"`
	GroupOrder []string `json:"groupOrder"`
}

type groupRemovePayload struct {
	CategoryID string `json:"categoryId"`
	ID         string `json:"id"`
}

type itemGroupTransferPayload struct {
	CategoryID string `json:"categoryId"`
	ID         string `json:"id"`
	GroupID    string `json:"groupId"`
}

type categoryDesktopLayoutSavePayload struct {
	CategoryID string               `json:"categoryId"`
	GroupID    string               `json:"groupId"`
	Items      []desktopLayoutPatch `json:"items"`
}

type categoryWallpaperPayload struct {
	CategoryID string            `json:"categoryId"`
	Wallpaper  *desktopWallpaper `json:"wallpaper"`
}

type categoryIconLayoutPayload struct {
	CategoryID string            `json:"categoryId"`
	IconLayout desktopIconLayout `json:"iconLayout"`
}

type categoryContainerItemsPlacement struct {
	CategoryID  string                 `json:"categoryId"`
	ContainerID string                 `json:"containerId"`
	MovedID     string                 `json:"movedId,omitempty"`
	Items       []containerLayoutPatch `json:"items"`
}

type categoryCreateContainerFromItemsPayload struct {
	CategoryID   string           `json:"categoryId"`
	SourceItemID string           `json:"sourceItemId"`
	TargetItemID string           `json:"targetItemId"`
	Layout       folderGridLayout `json:"layout"`
}

type categoryExtractContainerItemToDesktopPayload struct {
	CategoryID  string               `json:"categoryId"`
	ContainerID string               `json:"containerId"`
	ItemID      string               `json:"itemId"`
	Items       []desktopLayoutPatch `json:"items"`
}

type collectionsDataHealth struct {
	OK            bool   `json:"ok"`
	Error         string `json:"error,omitempty"`
	SchemaVersion int    `json:"schemaVersion,omitempty"`
	DataVersion   int    `json:"dataVersion,omitempty"`
}

type collectionsHealth struct {
	OK      bool                  `json:"ok"`
	DataDir string                `json:"dataDir"`
	Time    string                `json:"time"`
	Data    collectionsDataHealth `json:"data"`
}

type desktopAsset struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

type assetImportSource struct {
	Name  string
	Ext   string
	Bytes []byte
	Size  int64
}

type metaDoc struct {
	SchemaVersion int    `json:"schemaVersion"`
	DataVersion   int    `json:"dataVersion"`
	UpdatedAt     string `json:"updatedAt"`
}
