import time
import subprocess
import os
import signal
import sys
import shutil
import urllib.request
import stat
import platform
import socket
from playwright.sync_api import sync_playwright, expect

# Constants
OIL_BINARY = os.path.abspath("./oil")
MOCK_SERVER_BINARY = os.path.abspath("./tests/mock_ollama/mock_server")
TTYD_BINARY = os.path.abspath("./ttyd")

def get_free_port():
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("", 0))
        return s.getsockname()[1]

def download_ttyd():
    if shutil.which("ttyd"):
        return "ttyd"

    if os.path.exists(TTYD_BINARY):
        return TTYD_BINARY

    print("Downloading ttyd...")
    system = platform.system().lower()
    machine = platform.machine().lower()

    if machine == "x86_64":
        arch = "x86_64"
    elif machine in ["aarch64", "arm64"]:
        arch = "aarch64"
    elif machine == "i386":
        arch = "i686"
    else:
        print(f"Unsupported architecture: {machine}")
        sys.exit(1)

    if system == "linux":
        url = f"https://github.com/tsl0922/ttyd/releases/download/1.7.3/ttyd.{arch}"
        try:
            urllib.request.urlretrieve(url, TTYD_BINARY)
            st = os.stat(TTYD_BINARY)
            os.chmod(TTYD_BINARY, st.st_mode | stat.S_IEXEC)
            return TTYD_BINARY
        except Exception as e:
            print(f"Failed to download ttyd: {e}")
            sys.exit(1)
    else:
        print("On non-Linux systems, please ensure 'ttyd' is installed and in your PATH.")
        sys.exit(1)

def build_binaries():
    print("Building Mock Server...")
    subprocess.run(["go", "build", "-o", MOCK_SERVER_BINARY, "tests/mock_ollama/mock_server.go"], check=True)

    print("Building Oil...")
    subprocess.run(["go", "build", "-o", OIL_BINARY], check=True)

def start_process(command, env=None):
    creationflags = 0
    preexec_fn = None
    if platform.system() == "Windows":
        creationflags = subprocess.CREATE_NEW_PROCESS_GROUP
    else:
        preexec_fn = os.setsid

    process = subprocess.Popen(
        command,
        env=env,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        preexec_fn=preexec_fn,
        creationflags=creationflags,
        text=True
    )
    return process

def cleanup(processes):
    print("Cleaning up processes...")
    for p in processes:
        if p.poll() is None:
            try:
                if platform.system() == "Windows":
                     p.terminate()
                else:
                    os.killpg(os.getpgid(p.pid), signal.SIGTERM)
            except ProcessLookupError:
                pass

    if os.path.exists(MOCK_SERVER_BINARY):
        os.remove(MOCK_SERVER_BINARY)
    if os.path.exists(OIL_BINARY):
        os.remove(OIL_BINARY)
    if os.path.exists(TTYD_BINARY):
        os.remove(TTYD_BINARY)

def run_test():
    processes = []

    ttyd_path = download_ttyd()
    build_binaries()

    mock_port = get_free_port()
    ttyd_port = get_free_port()

    print(f"Using Mock Port: {mock_port}, TTYD Port: {ttyd_port}")
    ttyd_url = f"http://localhost:{ttyd_port}"

    # 1. Start Mock Server
    print("Starting Mock Ollama Server...")
    mock_env = os.environ.copy()
    mock_env["PORT"] = str(mock_port)
    mock_server = start_process([MOCK_SERVER_BINARY], env=mock_env)
    processes.append(mock_server)
    time.sleep(1)

    if mock_server.poll() is not None:
        print("Mock server failed to start.")
        return

    # 2. Start TTYD
    print("Starting TTYD with Oil...")
    oil_env = os.environ.copy()
    oil_env["OLLAMA_HOST"] = f"http://127.0.0.1:{mock_port}"

    # Updated: Pass --model llama3 to skip model selection TUI
    ttyd_cmd = [ttyd_path, "-p", str(ttyd_port), OIL_BINARY, "--model", "llama3"]
    ttyd_process = start_process(ttyd_cmd, env=oil_env)
    processes.append(ttyd_process)
    time.sleep(2)

    if ttyd_process.poll() is not None:
        print("TTYD failed to start.")
        return

    with sync_playwright() as p:
        browser = p.chromium.launch(headless=True)
        page = browser.new_page()

        try:
            print("Navigating to TTYD (Interactive Mode)...")
            page.goto(ttyd_url)

            print("Waiting for terminal...")
            page.wait_for_selector(".terminal", timeout=10000)

            print("Typing prompt 'hello'...")
            page.keyboard.type("hello")
            page.keyboard.press("Enter")

            print("Waiting for response 'Hello there!'...")

            found = False
            content = ""
            for i in range(40):
                content = page.content()
                if "Hello there!" in content:
                    found = True
                    break
                try:
                    text = page.evaluate("window.term.selectAll(); window.term.getSelection();")
                    if "Hello there!" in text:
                        found = True
                        break
                except:
                    pass
                time.sleep(0.5)

            if not found:
                 print("--- Terminal Content Dump ---")
                 # Try to get text content from xterm
                 try:
                     text = page.evaluate("window.term.selectAll(); window.term.getSelection();")
                     print(text)
                 except:
                     print("Could not extract text from terminal.")
                 print("-----------------------------")
                 raise Exception("Expected text 'Hello there!' not found in terminal output.")

            print("Interactive test successful: Found response 'Hello there!'.")

            # Verify REPL: Wait for prompt again and send another message
            print("Testing REPL: Sending second prompt 'second turn'...")
            # We assume the prompt is back.
            # Give it a moment to re-render the prompt.
            # The loop in main.go needs to restart the TUI.
            time.sleep(2)
            page.keyboard.type("second turn")
            page.keyboard.press("Enter")

            print("Waiting for response to second turn...")

            # We check if 'second turn' is visible, meaning we typed it in.
            # And we wait for 'Hello there!' again. Since it's already there, we might not distinguish.
            # But if the loop works, the previous output remains.

            found_second = False
            for i in range(20):
                content = page.evaluate("window.term.selectAll(); window.term.getSelection();")
                if "Response to second turn" in content:
                    found_second = True
                    break
                time.sleep(0.5)

            if not found_second:
                 raise Exception("Expected response 'Response to second turn' not found in terminal output.")

            print("REPL test successful: Found second response.")

        except Exception as e:
            print(f"Interactive Test failed: {e}")
            raise e
        finally:
             browser.close()

    # Kill TTYD
    if ttyd_process.poll() is None:
        if platform.system() == "Windows":
             ttyd_process.terminate()
        else:
            os.killpg(os.getpgid(ttyd_process.pid), signal.SIGTERM)
        processes.remove(ttyd_process)

    # 3. Test --cmd flag
    print("Starting TTYD with Oil --cmd...")
    ttyd_cmd_flag = [ttyd_path, "-p", str(ttyd_port), OIL_BINARY, "--cmd", "--model", "llama3", "cmd"]
    ttyd_process_cmd = start_process(ttyd_cmd_flag, env=oil_env)
    processes.append(ttyd_process_cmd)
    time.sleep(2)

    with sync_playwright() as p:
        browser = p.chromium.launch(headless=True)
        page = browser.new_page()

        try:
            print("Navigating to TTYD (Cmd Mode)...")
            page.goto(ttyd_url)

            print("Waiting for terminal...")
            page.wait_for_selector(".terminal", timeout=10000)

            found_prompt = False
            for _ in range(40):
                content = page.content()
                if "Execute the following command?" in content:
                    found_prompt = True
                    break
                try:
                    text = page.evaluate("window.term.selectAll(); window.term.getSelection();")
                    if "Execute the following command?" in text:
                        found_prompt = True
                        break
                except:
                    pass
                time.sleep(0.5)

            if not found_prompt:
                 raise Exception("Expected prompt 'Execute the following command?' not found.")

            print("Found confirmation prompt. Executing...")
            page.keyboard.press("e")
            time.sleep(1)
            print("Cmd test successful.")

        except Exception as e:
            print(f"Cmd Test failed: {e}")
            raise e
        finally:
            browser.close()

    # Kill TTYD
    if ttyd_process_cmd.poll() is None:
        if platform.system() == "Windows":
             ttyd_process_cmd.terminate()
        else:
            os.killpg(os.getpgid(ttyd_process_cmd.pid), signal.SIGTERM)
        processes.remove(ttyd_process_cmd)

    # 4. Test Context Limit Truncation
    print("Starting TTYD with Oil (Large Input Pipe)...")

    # Generate large input (> 2048 tokens * 4 chars)
    # Mock limit is 2048. Safe limit 1843.
    # 2048 * 4 = 8192 chars.
    # Let's send 10000 chars.
    large_input = "a" * 10000

    # We pipe this to oil. TTYD can run: `echo input | ./oil ...`
    # But shell pipes in TTYD arguments are tricky.
    # Instead, we can write to file and cat it?
    # Or just use python to feed stdin to ttyd?
    # TTYD exposes the terminal. If we want to pipe TO oil, we run: `ttyd bash -c "echo ... | ./oil"`

    # Note: `ttyd` runs the command. If we want to test `cat file | oil`, we need to run a shell command in ttyd.

    # Create large file
    with open("large_input.txt", "w") as f:
        f.write(large_input)

    shell_cmd = f"cat {os.path.abspath('large_input.txt')} | {OIL_BINARY} -q --model test"
    ttyd_pipe_flag = [ttyd_path, "-p", str(ttyd_port), "sh", "-c", shell_cmd]

    ttyd_process_pipe = start_process(ttyd_pipe_flag, env=oil_env)
    processes.append(ttyd_process_pipe)
    time.sleep(2)

    with sync_playwright() as p:
        browser = p.chromium.launch(headless=True)
        page = browser.new_page()

        try:
            print("Navigating to TTYD (Pipe Mode)...")
            page.goto(ttyd_url)

            print("Waiting for terminal...")
            page.wait_for_selector(".terminal", timeout=10000)

            # Expect "Warning: Input truncated" in output (stderr usually printed to terminal)
            # The mocked limit is 2048.
            # 10000 chars / 4 = 2500 tokens.
            # Safe limit ~1843 tokens (~7372 chars).
            # So it should truncate.

            found_warning = False
            for _ in range(40):
                content = page.content()
                if "Warning: Input truncated" in content:
                    found_warning = True
                    break
                try:
                    text = page.evaluate("window.term.selectAll(); window.term.getSelection();")
                    if "Warning: Input truncated" in text:
                        found_warning = True
                        break
                except:
                    pass
                time.sleep(0.5)

            if not found_warning:
                 # It's possible the warning printed and process exited quickly.
                 # ttyd might close or show "exited" overlay.
                 # But text should remain in DOM/canvas.
                 # Let's check text again.
                 try:
                    text = page.evaluate("window.term.selectAll(); window.term.getSelection();")
                    print(f"Pipe Output: {text[:200]}...") # Debug
                 except:
                    pass

                 raise Exception("Expected warning 'Input truncated' not found.")

            print("Pipe test successful: Found truncation warning.")

        except Exception as e:
            print(f"Pipe Test failed: {e}")
            raise e
        finally:
            browser.close()

    cleanup(processes)
    if os.path.exists("large_input.txt"):
        os.remove("large_input.txt")

if __name__ == "__main__":
    try:
        run_test()
    except Exception as e:
        print(f"Test suite failed: {e}")
        sys.exit(1)
