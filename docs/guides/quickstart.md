# Run your first task

[Home](../../README.md) · [文档目录](../README.md) · [Development and security](../engineering/development.md)

Use Go 1.27.3 or newer and Git. The desktop demo needs a display. The terminal example works without a window. Both examples use a scripted agent and need no provider credentials.

## Desktop

```sh
git clone https://github.com/joei4cm/Woody.git
cd Woody
go run ./cmd/woody-ui --fixture
```

Use a disposable Git checkout, such as the fixture below. Select the scripted agent, describe a change and send it with **Ctrl Enter** or **⌘ Enter**. Check the plan and test command. Add **Shift** to the shortcut to start the plan. In review, inspect the test result and diff, then choose whether to keep or revert the change. Keeping changes leaves them in the working tree.

For real work, launch `go run ./cmd/woody-ui`. Open **Agents & models**, configure a trusted CLI or API connection and check it before sending project context. Without Linux `strace`, desktop CLI tasks use a temporary Git copy. See [runtime choices](agent-runtime.md) for the approval and tracing limits.

## Terminal demo

From the Woody checkout, create a fresh scratch repository. No existing files are deleted.

```sh
demo=$(mktemp -d)
cp -R testdata/tiny/. "$demo/"
git -C "$demo" init -q
git -C "$demo" add -A
git -C "$demo" -c user.email=demo@example.org -c user.name=Demo commit -qm baseline
echo "$demo"
```

First try a rollback, then keep the same edit in this scratch repository.

```sh
WOODY_FAKE_AGENT=happy go run ./cmd/woody-headless run "$demo" "add Sub" --revert
WOODY_FAKE_AGENT=happy go run ./cmd/woody-headless run "$demo" "add Sub" --keep
git -C "$demo" diff
```

Expect `state reverted` and `baseline_equal true` on the first run and `state kept` on the second. The final diff shows the new `Sub` function. For failure handling, start with a fresh fixture and try `WOODY_FAKE_AGENT=fail_test` or `WOODY_FAKE_AGENT=fail_agent` without a decision flag. The former leaves a failing change in review. The latter exercises recovery after a partial write.

## Find work again

Use **Ctrl K** or **⌘ K** to search commands, project names and the active project's tasks. Search by owner, status or a reference such as `#42`. Selecting a task opens its details. It never starts a run. On a paired mobile device, use **Tasks → Board** and filter by review status. **Add to draft** appends the goal for editing.

![Finding tasks related to Issue 42](../media/tour/finder-en.png)

See [task search](find-tasks.md), [device pairing](../devices/devices.md) and [the documentation index](../README.md) for more workflows. The detailed guides are primarily in Chinese.
