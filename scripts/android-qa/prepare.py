"""Instrument a disposable Expo Android prebuild for USB-only QA."""
from pathlib import Path
import sys

root = Path(sys.argv[1]).resolve()
if root.parent != Path.home() / 'Library/Caches' or not root.name.startswith('WeevQA.'):
    raise SystemExit('Expected isolated WeevQA cache')
app = root / 'app'
android = app / 'android/app'
main = android / 'src/main'

def edit(path, source, target):
    text = path.read_text()
    if text.count(source) != 1:
        raise SystemExit(f'Unexpected template in {path}: {source}')
    path.write_text(text.replace(source, target))

label = root.name.split('.')[1]
(app / 'src/platform/Diagnostics.js').write_text(
    Path(__file__).with_name('Diagnostics.js').read_text().replace('BUILD_LABEL',label))
layout = app / 'src/app/_layout.tsx'
edit(layout, '</SessionProvider>', '</SessionProvider>\n      <Diagnostics />')
layout.write_text("import { Diagnostics } from '@/platform/Diagnostics';\n" + layout.read_text())
edit(app/'src/api/catalog.ts', 'process.env.EXPO_PUBLIC_API_URL', "'https://weevcrafts.com'")
edit(android/'build.gradle', "applicationId 'com.weevcrafts.mobile'", "applicationId 'com.weevcrafts.mobile.qa'")
edit(android/'build.gradle', "apply plugin: 'com.google.gms.google-services'", '// QA has no Firebase registration')
edit(main/'res/values/strings.xml', '>WeevCrafts<', '>WeevCrafts QA<')
manifest = main/'AndroidManifest.xml'
edit(manifest, 'android:scheme="weevcrafts"', 'android:scheme="weevcraftsqa"')
edit(manifest, 'android:allowBackup="true"', 'android:allowBackup="false" android:usesCleartextTraffic="false"')
edit(main/'java/com/weevcrafts/mobile/MainApplication.kt','super.onCreate()', r'''super.onCreate()
    runCatching {
      val file = java.io.File(filesDir, "qa-native.txt")
      val old = Thread.getDefaultUncaughtExceptionHandler()
      if (old != null) Thread.setDefaultUncaughtExceptionHandler { thread, error ->
        try {
          val frames = error.stackTrace.take(5).joinToString(" ") {
            it.className.substringAfterLast('.')+"."+it.methodName+":"+it.lineNumber
          }
          // Some release exceptions bypass ErrorUtils. Retain only bundle offsets.
          val offsets = if (error.javaClass.simpleName == "JavascriptException") {
            Regex("""index\.android\.bundle(:[0-9]{1,7}:[0-9]{1,9})(?=\)?\s*(?:\n|$))""")
              .findAll(error.message.orEmpty().take(16384)).take(6)
              .joinToString(" ") { it.groupValues[1] }
          } else ""
          if (file.length() > 32768) file.delete()
          file.appendText(java.time.Instant.now().toString()+" "+error.javaClass.simpleName+" "+frames+" "+offsets+"\n")
        } catch (_: Throwable) {
        } finally {
          old.uncaughtException(thread, error)
        }
      }
    }'''.replace('java.time.Instant.now().toString()', 'java.text.SimpleDateFormat("yyyy-MM-dd HH:mm:ss", java.util.Locale.US).apply { timeZone = java.util.TimeZone.getTimeZone("UTC") }.format(java.util.Date())'))
