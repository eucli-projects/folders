package main

import (
	"os"
	"path/filepath"
)

func allViewContainersMigration() dataMigration {
	return dataMigration{
		ID: "folders-data-v10-to-v11-all-view-containers", FromVersion: 10, ToVersion: 11,
		Description: "Add desktop container support to the all-category view",
		Recovery: migrationRecoverySpec{
			AffectedPaths: []string{dataFile, metaFile, migrationStateFile},
			Notes:         []string{"Preserves all existing all-view groups, item references, and layouts while initializing empty containers."},
		},
		Apply: func(svc *service) error {
			payload, err := os.ReadFile(filepath.Join(svc.dataDir, dataFile))
			if err != nil {
				return err
			}
			doc, err := decodeVersionedLegacyDoc(payload, 10)
			if err != nil {
				return err
			}
			normalized, err := normalizeLegacyCollectionsDocWithOrder(doc, doc.CategoryOrder, 11)
			if err != nil {
				return err
			}
			normalized.UpdatedAt = nowText()
			return writeJSON(filepath.Join(svc.dataDir, dataFile), normalized)
		},
	}
}
