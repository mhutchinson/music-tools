# BPM Tapper CLI

A terminal-based, interactive tool for measuring and working with tempo (BPM) written in Go.

## Features

- 🎹 **Tap Spacebar to Measure BPM**: Just press the Spacebar along with any beat to measure the tempo.
- 📐 **Supports Multiple Time Signatures**: Comes preconfigured with `4/4`, `3/4`, `2/4`, `6/8` (both compound 2-beat and simple 6-beat modes), `12/8`, `5/4`, and `7/8`.
- ⏱️ **Visual Beat Pulsing**: The screen border and beat counter pulse visually on the beat.
- 🔊 **Audible Metronome**: Toggle a terminal beep to play metronome clicks in sync with your rhythm.
- 🧠 **Dynamic Phase Synchronization**: The metronome automatic ticks adjust phase immediately when you tap, keeping it perfectly aligned with your physical taps.
- 📊 **Tapping Consistency Meter**: Calculates the standard deviation and coefficient of variation of your taps to rate your consistency (Excellent, Good, Okay, Loose).
- ⚡ **Instantly Responsive UI**: Built using Bubble Tea and styled with Lipgloss.

## Installation & Running

Ensure you have [Go](https://go.dev/doc/install) installed.

### Run Directly
```bash
go run .
```

### Build Binary
```bash
go build -o bpm-tapper
./bpm-tapper
```

## How It Works

1. **BPM Calculation**: The application tracks the precise timestamps of your last 16 taps. It computes the average time interval between consecutive taps and converts it to Beats Per Minute ($BPM = 60 / \text{interval}$).
2. **Auto-Metronome**: Once a BPM is calculated, an internal metronome begins ticking. It automatically advances the beat counter based on the active time signature.
3. **Phase Syncing**: Every time you tap, the internal metronome resets its timer phase. This ensures the next tick occurs exactly one beat interval after your latest tap, allowing you to guide the metronome phase dynamically.
4. **Consistency Index**: Tapping rhythm has natural human variations. The tool calculates the Coefficient of Variation ($CV = \frac{\sigma}{\mu} \times 100\%$). A lower $CV$ represents higher consistency:
   - **Excellent**: $CV < 1.5\%$ (very precise timing)
   - **Good**: $CV < 3.5\%$
   - **Okay**: $CV < 6.0\%$
   - **Loose**: $CV \ge 6.0\%$

## Keyboard Controls

| Key | Action |
| --- | --- |
| `[Space]` | Tap the beat |
| `[R]` | Reset tap history and BPM |
| `[←]` / `[→]` or `[Tab]` | Cycle through time signatures |
| `[M]` / `[A]` | Toggle metronome click sound |
| `[Q]` / `[Esc]` | Quit the application |

### Time Signature Direct Shortcuts
- `[4]` : Switch to 4/4
- `[3]` : Switch to 3/4
- `[2]` : Switch to 2/4
- `[6]` : Switch to 6/8 (Compound 2-beat)
- `[5]` : Switch to 5/4
- `[7]` : Switch to 7/8
