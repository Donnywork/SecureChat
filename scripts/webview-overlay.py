"""Select nonpersistent stores before Wails constructs a native WebView."""
import pathlib
import shutil
import subprocess

subprocess.run(['go', 'mod', 'download', 'github.com/wailsapp/wails/v2'], check=True)
root = pathlib.Path(subprocess.check_output(
    ['go', 'list', '-m', '-f', '{{.Dir}}', 'github.com/wailsapp/wails/v2'], text=True).strip())
output = pathlib.Path('build/webview')
output.mkdir(exist_ok=True)
local = output / root.name
if not local.exists():
    shutil.copytree(root, local)
changes = {
    'darwin/WailsContext.m': [
        ('WKWebViewConfiguration *config = [WKWebViewConfiguration new];',
         'WKWebViewConfiguration *config = [WKWebViewConfiguration new];\n'
         '    config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];'),
        ('if ( returnCode != NSModalResponseOK) {\n            processOpenFileDialogResponse("[]");',
         'if ( returnCode != NSModalResponseOK) {\n            processOpenFileDialogResponse(returnCode == NSModalResponseCancel ? "[]" : "");')],
    'darwin/dialog.go': [
        ('result := <-openFileDialogResponse',
         'result := <-openFileDialogResponse\n\tif result == "" { return nil, fmt.Errorf("macOS could not open the file chooser") }')],
    'darwin/WailsWebView.m': [
        ('const char *fs_path = [url fileSystemRepresentation];',
         'if (![url isFileURL] || [[url path] containsString:@"\\n"]) continue;\n'
         '    const char *fs_path = [url fileSystemRepresentation];')],
    'linux/window.c': [
        ('webkit_web_view_new_with_user_content_manager((WebKitUserContentManager *)contentManager)',
         'g_object_new(WEBKIT_TYPE_WEB_VIEW, "is-ephemeral", TRUE, "user-content-manager", contentManager, NULL)'),
        ('WebKitWebContext *context = webkit_web_context_get_default();',
         'WebKitWebContext *context = webkit_web_view_get_context(WEBKIT_WEB_VIEW(webview));'),
        ('g_signal_connect(G_OBJECT(webview), "drag-data-received", G_CALLBACK(onDragDataReceived), NULL);\n'
         '        g_signal_connect(G_OBJECT(webview), "drag-drop", G_CALLBACK(onDragDrop), NULL);',
         'GtkTargetEntry target = {"text/uri-list", 0, 0};\n'
         '        gtk_drag_dest_set(GTK_WIDGET(window), GTK_DEST_DEFAULT_ALL, &target, 1, GDK_ACTION_COPY);\n'
         '        g_signal_connect(window, "drag-data-received", G_CALLBACK(onNativeDrop), NULL);')],
    'windows/frontend.go': [
        ('go f.dispatchMessage(message)', 'if !strings.HasPrefix(message, "D") { go f.dispatchMessage(message) }'),
        ('if strings.HasPrefix(message, "file:drop") {', 'if strings.HasPrefix(message, "file:drop:") {'),
        ('if len(coords) == 2 {', 'if len(coords) == 2 && !strings.Contains(coords[1], ":") {')]
}
# Native and WebView binding messages have separate entry points before the
# shared dispatcher. Only native drops may carry filesystem paths.
for platform in ('darwin', 'linux'):
    changes[platform + '/frontend.go'] = [('f.processMessage(msg.message)',
        'if len(msg.message) > 0 && msg.message[0] != \'D\' { f.processMessage(msg.message) }')]
for name, replacements in changes.items():
    source = root / 'internal/frontend/desktop' / name
    text = source.read_text(encoding='utf-8')
    if name == 'linux/window.c':
        start = text.index('char *droppedFiles = NULL;')
        end = text.index('// WebView\n', start)
        text = text[:start] + pathlib.Path('packaging/gtk-file-drop.c.in').read_text(encoding='utf-8') + text[end:]
    for before, after in replacements:
        if text.count(before) != 1:
            raise SystemExit(f'Review WebView integration after Wails update: {name}')
        text = text.replace(before, after)
    patched = local / source.relative_to(root)
    patched.chmod(0o644)
    patched.write_text(text, encoding='utf-8')
shutil.copyfile('go.mod', 'build/desktop.mod')
shutil.copyfile('go.sum', 'build/desktop.sum')
subprocess.run(['go', 'mod', 'edit', '-modfile=build/desktop.mod',
                f'-replace=github.com/wailsapp/wails/v2=./{local.as_posix()}'], check=True)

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
    text = (source / 'pkg/edge/chromium.go').read_text(encoding='utf-8')
    if text.count(before) != 1:
        raise SystemExit('Review WebView2 controller integration after update')
    chromium = edge / 'chromium.go'
    chromium.chmod(0o644)
    chromium.write_text(text.replace(before, 'env.createPrivateController(e.hwnd, e.controllerCompleted)'), encoding='utf-8')
    subprocess.run(['go', 'mod', 'edit', '-modfile=build/desktop.mod', f'-replace={name}=./{dst.as_posix()}'], check=True)
