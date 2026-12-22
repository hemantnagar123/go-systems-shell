# POSIX-inspired Shell in Go

A custom interactive command-line shell interpreter written from scratch in Go, without `readline` or any shell framework. Its only direct dependency is `golang.org/x/term`, which switches the terminal to raw mode.

This project explores low-level systems programming, focusing on raw terminal I/O processing, custom asynchronous job management, stream routing pipelines, and manual terminal escape sequence parsing.

## 📺 Demo

> [!TIP]







https://github.com/user-attachments/assets/29ac1163-f10a-47a6-88b2-2d7207c2eee5



*Context-aware tab completion processing file structures.*


*Arrow-key history cycling and asynchronous background execution tracking.*

---

## 🛠️ Supported Features

* **Builtin Commands:** Implements custom internal handlers for `echo`, `pwd`, `cd`, `type`, `history`, `jobs`, and `complete`.
* **Job Control Workflows:** Supports asynchronous background process fork execution (`&`), real-time job registry listing, and task completion state reporting.
* **Pipeline Streams:** Coordinates multi-stage process chains (`external | external`, `builtin | external`, or `external | builtin`) via synchronous execution blocks.
* **Stream Redirection:** Full structural support for:
* Standard output overwrites (`>` or `1>`) and appends (`>>` or `1>>`).
* Standard error overwrites (`2>`) and appends (`2>>`).


* Input from a file (`<`).


* **Interactive Terminal Features:** Tab completion for commands, files and names with spaces, programmable completion scripts (`complete -C`), and a history that is kept between sessions.
* **Line Editing:** Left, Right, Home, End, Delete, Ctrl+A, Ctrl+E, Ctrl+U, Ctrl+L and Ctrl+C. Lines can be longer than one row, and letters such as `é` and `न` work.
* **Words:** Single and double quotes, backslashes, `$VAR`, `${VAR}` and `~`.

---

## 🧠 The Technical Deep Dive: Canonical vs. Raw Mode

The fundamental challenge of this project was breaking away from basic line-by-line inputs to implement a real-time character interception loop.

```
+-----------------------------------------------------------------------------------+
|  CANONICAL MODE (Default OS)                                                     |
|  Keystrokes -> [OS Line Discipline Buffer] -> (Waits for \n) -> Passed to Go     |
+-----------------------------------------------------------------------------------+
                                         VS
+-----------------------------------------------------------------------------------+
|  RAW MODE (Custom Terminal Engine)                                                |
|  Keystrokes -> Passed Instantly Byte-by-Byte to os.Stdin.Read -> Manual Processing|
+-----------------------------------------------------------------------------------+

```

### The Canonical Constraints

Operating systems defaults to running terminals in **Canonical (Cooked) Mode**. The terminal driver buffers characters inside an internal line-discipline layer, handling deletions internally and waiting until the user presses **Enter** before sending anything to the application. This makes instant features like live tab-completions, single-character checking, or history scrolling structurally impossible.

### Transitioning to Raw Mode

Shifting the terminal into **Raw Mode** via `term.MakeRaw` feeds keystrokes directly into `os.Stdin.Read` byte-by-byte. This bypassed automatic OS line-buffering but required handling standard terminal inputs manually:

* **The Ctrl+D Trap:** Raw mode captures `Ctrl+D` as the literal ASCII control byte `4` instead of a traditional `io.EOF`. The loop explicitly intercepts this byte on an empty line to forward a manual exit signal.
* **Manual Line Editing & Escape Sequences:** Backspace sends the byte `127`, and arrow keys send several bytes (`\x1b[A` for up). The editor in `editor.go` keeps the line and the cursor position, and draws the line again after every key.
* **Long Lines:** The terminal wraps a long line by itself, so the editor counts rows to find the start of the line again. The tests check this with a small simulated screen.
---

## 🛠️ Key Architectural Solutions

* **Zombie Process Reaping:** Each background job has its own goroutine that calls `cmd.Wait()`. When the program ends, the system can remove it, and the job is shown as `Done` before the next prompt.
  
* **Thread-Safe Job Registry:** Protects the shared background jobs array with a `sync.Mutex` to prevent data races between the shell and the goroutines that watch the jobs. The tests check this with the race detector.
  
* **One-Pass Parsing:** Quotes, backslashes, variables and symbols are read in a single pass. So `"a|b"` stays one word, and `'$HOME'` is not replaced.

* **No Blocked Pipes:** All commands of a pipe run at the same time, and the shell closes its own copies of each pipe. Otherwise a reader would wait forever for the end of its input.

* **Path Reconstruction:** Tracks typed relative path prefixes (like `./` or `../`) during tab completion, manually re-weaving them into matching outputs to prevent input-line desynchronization.

---

## 💻 Getting Started

### Prerequisites

* Go 1.26. Versions from 1.21 on download it by themselves.

### Build and Run

1. Clone this repository onto your machine:
```bash
git clone https://github.com/hemantnagar123/go-systems-shell.git
cd go-systems-shell

```


2. Compile the binary framework:
```bash
go build -o my_shell.exe .

```


3. Boot up your new custom interactive environment:
```bash
./my_shell.exe

```

### Tests

```bash
go test ./...                                  # all tests
go test -race ./...                            # with the race detector
go test -run xxx -fuzz FuzzParseLine -fuzztime 30s .   # random command lines
go test -run xxx -fuzz FuzzEditor -fuzztime 30s .      # random keys
```
