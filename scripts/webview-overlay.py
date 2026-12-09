"""Build with private WebViews and deliver only native file drops to Go."""
import pathlib
import shutil
import subprocess

module = 'github.com/wailsapp/wails/v3'
subprocess.run(['go', 'mod', 'download', module], check=True)
root = pathlib.Path(subprocess.check_output(['go', 'list', '-m', '-f', '{{.Dir}}', module],
                                          text=True).strip())
local = pathlib.Path('build/webview') / root.name
if not local.exists():
    shutil.copytree(root, local)


def replace(text, old, new):
    if text.count(old) != 1:
        raise SystemExit(f'Review WebView integration after Wails update: {old!r}')
    return text.replace(old, new)


def patch(name, edit):
    source = root / name
    patched = local / name
    updated = edit(source.read_text(encoding='utf-8'))
    patched.chmod(0o644)
    patched.write_text(updated, encoding='utf-8')


def native_drop(text):
    start = text.index('\n', text.index('func (w *WebviewWindow) InitiateFrontendDropProcessing('))
    end = text.index('\n}', start)
    return text[:start] + '''
	if w.options.EnableFileDrop && !w.isDestroyed() {
		addDragAndDropMessage(w.id, filenames, nil)
	}''' + text[end:]


def reject_renderer_drop(text):
    start = text.index('case WindowFilesDropped:')
    end = text.index('case WindowSnapAssist:', start)
    return text[:start] + '''case WindowFilesDropped:
		return nil, errs.NewInvalidWindowCallErrorf("file drops require a native drop")
	''' + text[end:]


def private_mac(text):
    text = replace(text, '[config autorelease];',
                   '[config autorelease];\n\tconfig.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];')
    return replace(text, '[toolbar setShowsBaselineSeparator:!hideSeparator];',
                   'if (@available(macOS 15.0, *)) {} else { [toolbar setShowsBaselineSeparator:!hideSeparator]; }')


def private_gtk(text):
    signature = 'static WebKitWebView* get_webview_from_content_manager'
    text = replace(text, signature, '''static GtkWidget* new_private_webview(WebKitUserContentManager* manager) {
    return GTK_WIDGET(g_object_new(WEBKIT_TYPE_WEB_VIEW, "is-ephemeral", TRUE, "user-content-manager", manager, NULL));
}

''' + signature)
    text = replace(text, 'C.webkit_web_view_new_with_user_content_manager(manager)', 'C.new_private_webview(manager)')
    return replace(text, '''char *filename = g_filename_from_uri(filenames[iter], NULL, NULL);
        if (filename != NULL) {
            g_ptr_array_add(file_array, filename);
        }''', '''gchar *host = NULL;
        char *filename = g_filename_from_uri(filenames[iter], &host, NULL);
        if (filename != NULL && (host == NULL || *host == 0 || g_ascii_strcasecmp(host, "localhost") == 0)) {
            g_ptr_array_add(file_array, filename);
        } else {
            g_free(filename);
        }
        g_free(host);''')


def private_windows(text):
    # Secure Chat uses the HWND controller. Keep initialization and recovery InPrivate.
    for owner in ('env', 'e.environment'):
        text = replace(text, owner + '.CreateCoreWebView2Controller(e.hwnd, e.controllerCompleted)',
                       owner + '.createPrivateController(e.hwnd, e.controllerCompleted)')
    return text


patch('pkg/application/webview_window.go', native_drop)
patch('pkg/application/messageprocessor_window.go', reject_renderer_drop)
patch('pkg/application/webview_window_darwin.go', private_mac)
patch('pkg/application/linux_cgo_gtk3.go', private_gtk)
edge = pathlib.Path('internal/webview2/pkg/edge')
patch(edge / 'chromium.go', private_windows)
(local / edge).chmod(0o755)
shutil.copyfile('packaging/private-controller.go.in', local / edge / 'private_controller_windows.go')
shutil.copyfile('go.mod', 'build/desktop.mod')
shutil.copyfile('go.sum', 'build/desktop.sum')
subprocess.run(['go', 'mod', 'edit', '-modfile=build/desktop.mod',
                f'-replace={module}=./{local.as_posix()}'], check=True)
