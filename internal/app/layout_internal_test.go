package app

import "testing"

// The workflow list is granted the rows it wants first. The config pane then
// shrinks toward its floor, and the chains pane gives way after it.
func TestLayoutFor_SizesTheLeftColumnFromTheBottomUp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		height        int
		wantWorkflows int
		wantConfig    int
		wantChains    int
		config        int
		chains        int
		workflows     int
		wantHint      bool
	}{
		{
			name: "no workflow and no chains", height: 24, wantHint: true,
			wantConfig: configPaneEmptyHeight, config: 5, workflows: 16,
		},
		{
			name: "the config pane shrinks before chains", height: 22,
			wantConfig: configPaneChrome + 4, wantChains: chainsPaneChrome + 3,
			config: 8, chains: 6, workflows: 6,
		},
		{
			name: "one input beside two chains", height: 30,
			wantConfig: configPaneChrome + 1, wantChains: chainsPaneChrome + 2,
			config: 11, chains: 6, workflows: 11,
		},
		{
			name: "chains give ground only after the config pane is at its floor", height: 24,
			wantConfig: configPaneChrome + 8, wantChains: chainsPaneChrome + 6,
			config: 8, chains: 8, workflows: 6,
		},
		{
			name: "eight workflows keep their rows at 80x24", height: 24, wantWorkflows: 8 + workflowPaneChrome,
			wantConfig: configPaneChrome + 1, wantChains: chainsPaneChrome + 2,
			config: 10, chains: 0, workflows: 12,
		},
		{
			name: "a tall terminal gives the rest to the workflow list", height: 50,
			wantConfig: configPaneChrome + 3, wantChains: chainsPaneChrome + 2,
			config: 13, chains: 6, workflows: 29,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			box := layoutFor(120, tt.height, tt.wantWorkflows, tt.wantConfig, tt.wantChains, tt.wantHint)

			if box.configHeight != tt.config || box.chainsHeight != tt.chains || box.workflowHeight != tt.workflows {
				t.Errorf("config/chains/workflows are %d/%d/%d, want %d/%d/%d",
					box.configHeight, box.chainsHeight, box.workflowHeight, tt.config, tt.chains, tt.workflows)
			}

			stacked := box.workflowHeight + box.chainsHeight + box.chainsHintRows + box.configHeight
			if stacked != box.rightHeight {
				t.Errorf("the left column is %d rows against a right panel of %d", stacked, box.rightHeight)
			}

			if got := box.rightHeight + viewsFixedChromeHeight; got != tt.height {
				t.Errorf("the split covers %d rows, want %d", got, tt.height)
			}

			if box.leftWidth+box.rightWidth != 120 {
				t.Errorf("the split covers %d columns, want 120", box.leftWidth+box.rightWidth)
			}
		})
	}
}
