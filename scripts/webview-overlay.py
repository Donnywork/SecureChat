"""Select nonpersistent stores before Wails constructs a native WebView."""
import pathlib
import shutil
import subprocess

subprocess.run(['go', 'mod', 'download', 'github.com/wailsapp/wails/v2'], check=True)
root = pathlib.Path(subprocess.check_output(
    ['go', 'list', '-m', '-f', '{{.Dir}}', 'github.com/wailsapp/wails/v2'], text=True).strip())
output = pathlib.Path('build/webview').resolve()
output.mkdir(exist_ok=True)
local = output / root.name
if not local.exists():
    shutil.copytree(root, local)
changes = {
    'darwin/WailsContext.m': [
        ('WKWebViewConfiguration *config = [WKWebViewConfiguration new];',
         'WKWebViewConfiguration *config = [WKWebViewConfiguration new];\n'
         '    config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];')],
    'linux/window.c': [
        ('webkit_web_view_new_with_user_content_manager((WebKitUserContentManager *)contentManager)',
         'g_object_new(WEBKIT_TYPE_WEB_VIEW, "is-ephemeral", TRUE, "user-content-manager", contentManager, NULL)'),
        ('WebKitWebContext *context = webkit_web_context_get_default();',
         'WebKitWebContext *context = webkit_web_view_get_context(WEBKIT_WEB_VIEW(webview));')]
}
for name, replacements in changes.items():
    source = root / 'internal/frontend/desktop' / name
    text = source.read_text()
    for before, after in replacements:
        if text.count(before) != 1:
            raise SystemExit(f'Review WebView integration after Wails update: {name}')
        text = text.replace(before, after)
    patched = local / source.relative_to(root)
    patched.chmod(0o644)
    patched.write_text(text)
shutil.copyfile('go.mod', 'build/desktop.mod')
shutil.copyfile('go.sum', 'build/desktop.sum')
subprocess.run(['go', 'mod', 'edit', '-modfile=build/desktop.mod',
                f'-replace=github.com/wailsapp/wails/v2={local}'], check=True)

if subprocess.check_output(['go', 'env', 'GOOS'], text=True).strip() == 'windows':
    name = 'github.com/wailsapp/go-webview2'
    subprocess.run(['go', 'mod', 'download', name], check=True)
    source = pathlib.Path(subprocess.check_output(['go', 'list', '-m', '-f', '{{.Dir}}', name], text=True).strip())
    dst = output / source.name
    if not dst.exists():
        shutil.copytree(source, dst)
    edge = dst / 'pkg/edge'
    edge.chmod(0o755)
    shutil.copyfile('packaging/private-controller.go.in', edge / 'private_controller_windows.go')
    before = 'env.CreateCoreWebView2Controller(e.hwnd, e.controllerCompleted)'
    text = (source / 'pkg/edge/chromium.go').read_text()
    if text.count(before) != 1:
        raise SystemExit('Review WebView2 controller integration after update')
    chromium = edge / 'chromium.go'
    chromium.chmod(0o644)
    chromium.write_text(text.replace(before, 'env.createPrivateController(e.hwnd, e.controllerCompleted)'))
    subprocess.run(['go', 'mod', 'edit', '-modfile=build/desktop.mod', f'-replace={name}={dst}'], check=True)
