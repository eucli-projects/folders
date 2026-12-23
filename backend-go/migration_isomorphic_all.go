package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func isomorphicAllCategoryMigration() dataMigration {
	return dataMigration{
		ID:          "folders-data-v11-to-v12-isomorphic-all-category",
		FromVersion: 11,
		ToVersion:   12,
		Description: "Materialize all-view references into an independent first-class all category workspace",
		Recovery: migrationRecoverySpec{
			AffectedPaths: []string{dataFile, metaFile, migrationStateFile},
			Notes: []string{
				"Materializes every all-view item reference into an independent collection item in the first-class all category workspace.",
				"Preserves all groups, containers, desktop coordinates, container coordinates, icons, wallpapers, and UI state.",
			},
		},
		Apply: func(svc *service) error {
			return svc.migrateV11ToIsomorphicAll()
		},
	}
}

func (svc *service) migrateV11ToIsomorphicAll() error {
	payload, err := os.ReadFile(filepath.Join(svc.dataDir, dataFile))
	if err != nil {
		return err
	}
	v11, err := decodeVersionedLegacyDoc(payload, 11)
	if err != nil {
		return err
	}
	itemByRef := legacySourceItemByAllViewRef(v11.Categories)
	materialized := make([]collectionItem, 0, len(v11.AllView.Items))
	usedIDs := make(map[string]bool, len(v11.AllView.Items))
	for _, ref := range v11.AllView.Items {
		key := legacyAllViewRefKey(ref.CategoryID, ref.ItemID)
		src, ok := itemByRef[key]
		if !ok {
			return fmt.Errorf("all view source item not found during v12 migration: %s", key)
		}
		item := materializeAllViewItem(src, ref, materialized, usedIDs)
		usedIDs[item.ID] = true
		materialized = append(materialized, item)
	}
	containers := append([]desktopContainer(nil), v11.AllView.Containers...)
	if containers == nil {
		containers = []desktopContainer{}
	}
	allWorkspace := categoryWorkspace{
		ID:         "all",
		Groups:     v11.AllView.Groups,
		Items:      materialized,
		Containers: containers,
		Desktop:    v11.AllView.Desktop,
	}
	categories := make([]categoryWorkspace, 0, len(v11.Categories)+1)
	categories = append(categories, allWorkspace)
	categories = append(categories, v11.Categories...)

	activeCategoryID := normalizeCategoryID(v11.UIState.ActiveCategoryID)
	if activeCategoryID == "" {
		activeCategoryID = defaultCategoryID
	}
	v12 := collectionsDoc{
		SchemaVersion:    dataSchemaVersion,
		DataVersion:      dataVersion,
		ActiveCategoryID: activeCategoryID,
		CategoryOrder:    v11.CategoryOrder,
		Categories:       categories,
		UIState:          v11.UIState,
		UpdatedAt:        v11.UpdatedAt,
	}
	return svc.writeCollections(v12)
}

func materializeAllViewItem(src collectionItem, ref allViewItemReference, existing []collectionItem, usedIDs map[string]bool) collectionItem {
	id := legacyAllViewItemID(ref)
	if usedIDs[id] {
		id = uniqueCollectionItemID(existing, src.CreatedAtMS)
	}
	var iconCopy *desktopIcon
	if src.Icon != nil {
		cloned := *src.Icon
		iconCopy = &cloned
	}
	return collectionItem{
		WebNameSource:   src.WebNameSource,
		WebIconSource:   src.WebIconSource,
		ID:              id,
		Name:            src.Name,
		Target:          src.Target,
		GroupID:         ref.GroupID,
		PageOrder:       ref.PageOrder,
		ContainerID:     ref.ContainerID,
		CreatedAt:       src.CreatedAt,
		UpdatedAt:       src.UpdatedAt,
		CreatedAtMS:     src.CreatedAtMS,
		UpdatedAtMS:     src.UpdatedAtMS,
		Layout:          cloneLayoutPtr(ref.Layout),
		ContainerLayout: cloneLayoutPtr(ref.ContainerLayout),
		Icon:            iconCopy,
	}
}
