# Configuration Panel UX

## Layout

Four-region layout with status bar:
- **Status bar** (top): Shows chains count, live runs, chain execution status
- **Top-left**: Workflow list (or Input Details when an input is selected)
- **Top-right**: Tabbed panel (History, Chains, Live runs)
- **Bottom**: Configuration panel with table-based input display

```
+-------------------------------------------------------------------------+
|  Chains(2)  Live(3*)  Chain: deploy (2/3)                  lazydispatch |
+- Workflows ---------------+- [History] Chains  Live ---------------------+
| > deploy.yml              | > main                          2m ago       |
|   test.yml                |   feature/auth                  1h ago       |
|   build.yml               |   develop                       3h ago       |
|                           |                                              |
+---------------------------+----------------------------------------------+
| Configuration: deploy.yml                                                |
| Branch: [b b] main    Watch: [w] on    [R] reset all                          |
| ...inputs table...                                                       |
| [Tab] pane  [Enter] run  [h/l] tab  [?] help  [q] quit                   |
+--------------------------------------------------------------------------+
```

## Status Bar

The top status bar shows contextual information:
- The repository and the branch every dispatch targets
- `Chain: name (step/total)` - Current chain execution progress

## Tabbed Right Panel

Four tabs, stepped with `]t` and `[t` from anywhere:
- **Runs** - The newest run of each workflow on GitHub, or the open pull requests
- **Live** - Active watched runs with status icons
- **History** - Recent dispatches from this checkout
- **Flaky** - Pass rate per workflow

### Tab Navigation
| Key | Action |
|-----|--------|
| `]t` / `[t` | Next / previous tab |
| `j` / `k` | Navigate within tab |
| `Enter` | Select item |
| `d` | Clear run (Live tab) |
| `D` | Clear all completed (Live tab) |

### Live Runs Status Icons
| Icon | Status |
|------|--------|
| `o` | Queued |
| `*` | In progress |
| `✓` | Success |
| `✗` | Failure |
| `-` | Cancelled |

## Configuration Panel

### Header
```
Branch: [b b] feature/xyz    Watch: [w] off    [R] reset all
Filter: /env                                  (shown when active)
```

### Input Table
| # | Req | Name | Value | Default |
|---|-----|------|-------|---------|
| 1 | x | environment | production | dev |
| 2 |   | debug | true | false |
| 3 | x | version | dev | dev |  *(dimmed - at default)*
| 4 |   | tag | ("") | ("") |  *(italic - empty string)*

- Numbers 1-9, then 0 for 10th input; no numbers beyond
- `x` in Req column for required inputs
- Rows dimmed when value equals default
- Special values `("")` and `(null)` shown in italics
- `>` indicator for selected row
- Scroll indicators `^`/`v` when content overflows

### CLI Preview
```
Command:
...gh workflow run deploy.yml --ref main -f environment=production [Y]
```
Right-justified, truncated with `...` prefix if too long.

## Left Pane Mode Indicator

The left pane title changes based on context:
- **Workflows** - Default workflow list view
- **Workflows > Input** - Viewing input details
- **Workflows > Preview** - Previewing history entry

## Input Details Panel

When navigating inputs with `j/k`, the workflow pane transforms to show:
- Input name and required status
- Type and options (for choice inputs)
- Full description
- Current value and default

Press `Esc` to return to workflow list.

## Keyboard Shortcuts

### Navigation
| Key | Action |
|-----|--------|
| `Tab` / `Shift+Tab` | Switch panes |
| `h` / `l` | Move between the left column and the right panel |
| `]t` / `[t` | Next / previous tab (right panel) |
| `,` | Actions for what has focus |
| `j/k` or `Up/Down` | Navigate / Select input |
| `Enter` | Execute workflow or edit selected input |
| `space` | Check the selected row for a verb that acts on a set |
| `Esc` | Deselect input / Close modal |

### Workflows Pane
| Key | Action |
|-----|--------|
| `1-9` | Select workflow by number |
| `0` | Clear the workflow selection |
| `space` | Check the workflow, so `Enter` runs every checked one |

The `all workflows` row above the list is the cleared state: with it selected the
History tab shows every run rather than the selected workflow's.

### Config Panel
| Key | Action |
|-----|--------|
| `1-9`, `0` | Edit input by number |
| `e` | Edit the selected input |
| `b b` | Select branch |
| `w` | Toggle watch mode |
| `/` | Filter inputs (fuzzy match) |
| `Y` | Copy command to clipboard |
| `R` | Reset all inputs to defaults |

Digits are read by whichever pane has focus, so `3` picks the third workflow
from the workflows pane and edits the third input from the config pane.

### Runs and Chains
| Key | Action |
|-----|--------|
| `C` | Run a chain |
| `L` | Live run overview |
| `g l` | View logs for the selected entry |
| `,` then `m` | Remap inputs of a previewed entry |
| `d` / `D` | Stop watching one / all finished runs |

### Input Editing
| Key | Action |
|-----|--------|
| `Alt+D` | Restore default value |
| `Enter` | Confirm (or apply anyway if validation fails) |
| `Esc` | Cancel or keep editing |

## Modals

### Filter Modal
- Fuzzy search on input names
- Live match preview
- Filtered inputs remapped to 1-9, 0

### Reset Modal
- Shows diff of modified values: `current -> default`
- Confirm with `Enter/y`, cancel with `Esc/n`

### Edit Modals
- Description shown at top
- Options listed for choice type
- Default value shown below input
- Validation errors with "apply anyway" option

### Chain Status Modal
- Shows current step and total steps
- Displays workflow name for each step
- Status indicator for each step (pending, running, success, failed)
