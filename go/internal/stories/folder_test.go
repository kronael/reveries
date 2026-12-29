package stories

import "testing"

func TestFolderNameReadsADateAtTheStart(t *testing.T) {
	for folder, want := range map[string]string{
		"20240518_svatba":           "Svatba, 18 May 2024",
		"2026-05-02-vylet-krkonose": "Vylet krkonose, 2 May 2026",
		"20240812 čáp u moře":       "Čáp u moře, 12 August 2024",
		"2019_italie":               "Italie, 2019",
		"20240518_svatba/tabor":     "Svatba, 18 May 2024 / tabor",
		"trips/2024.01.31_ski":      "Ski, 31 January 2024",
		"2023_alps/20230803_hut/am": "Hut, 3 August 2023 / am",
		"20251399_x":                "20251399_x",
		"20240518":                  "20240518",
		"trips/beach":               "trips/beach",
		"IMG_2024_backup":           "IMG_2024_backup",
	} {
		if got := FolderName(folder); got != want {
			t.Errorf("%s = %q, want %q", folder, got, want)
		}
	}
	if got := Title("folder/20240518_svatba"); got != "Svatba, 18 May 2024" {
		t.Errorf("story = %q", got)
	}
}
