package design.halleluja.knightloader.remotewindow

import android.content.Intent
import expo.modules.kotlin.Promise
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import expo.modules.kotlin.records.Field
import expo.modules.kotlin.records.Record

class WindowRecord : Record {
  @Field val url: String = ""
  @Field val title: String = ""
  @Field val close: String = ""
  @Field val background: String = ""
  @Field val surface: String = ""
  @Field val text: String = ""
  @Field val accent: String = ""
  @Field val light: Boolean = false
}

/** Opens another instance's interface in a window of its own. */
class RemoteWindowModule : Module() {
  override fun definition() = ModuleDefinition {
    Name("KnightRemoteWindow")

    AsyncFunction("open") { options: WindowRecord, promise: Promise ->
      val activity = appContext.currentActivity
      if (activity == null) {
        promise.reject("window", "there is no screen to open the window on", null)
        return@AsyncFunction
      }
      // A second window settles the wait of the first, which would otherwise
      // never hear that it closed.
      RemoteWindowActivity.onClosed?.invoke()
      RemoteWindowActivity.onClosed = { promise.resolve(null) }
      val intent = Intent(activity, RemoteWindowActivity::class.java)
        .putExtra(RemoteWindowActivity.EXTRA_URL, options.url)
        .putExtra(RemoteWindowActivity.EXTRA_TITLE, options.title)
        .putExtra(RemoteWindowActivity.EXTRA_CLOSE, options.close)
        .putExtra(RemoteWindowActivity.EXTRA_BACKGROUND, options.background)
        .putExtra(RemoteWindowActivity.EXTRA_SURFACE, options.surface)
        .putExtra(RemoteWindowActivity.EXTRA_TEXT, options.text)
        .putExtra(RemoteWindowActivity.EXTRA_ACCENT, options.accent)
        .putExtra(RemoteWindowActivity.EXTRA_LIGHT, options.light)
      activity.runOnUiThread {
        try {
          activity.startActivity(intent)
        } catch (e: Exception) {
          RemoteWindowActivity.onClosed = null
          promise.reject("window", e.message ?: "the window would not open", e)
        }
      }
    }
  }
}
