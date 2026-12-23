package main

import (
	"os"
	"path/filepath"
)

func allViewGroupsMigration() dataMigration {
	return dataMigration{
		ID: "folders-data-v9-to-v10-all-view-groups", FromVersion: 9, ToVersion: 10,
		Description: "Keep previous all-view references and layouts in the original group",
		Recovery:    migrationRecoverySpec{AffectedPaths: []string{dataFile, metaFile, migrationStateFile}, Notes: []string{"Each original reference remains in the default all-view group."}},
		Apply: func(svc *service) error {
			payload, err := os.ReadFile(filepath.Join(svc.dataDir, dataFile))
			if err != nil {
				return err
			}
			doc, err := decodeVersionedLegacyDoc(payload, 9)
			if err != nil {
				return err
			}
			normalized, err := normalizeLegacyCollectionsDocWithOrder(doc, doc.CategoryOrder, 10)
			if err != nil {
				return err
			}
			normalized.UpdatedAt = nowText()
			return writeJSON(filepath.Join(svc.dataDir, dataFile), normalized)
		},
	}
}
