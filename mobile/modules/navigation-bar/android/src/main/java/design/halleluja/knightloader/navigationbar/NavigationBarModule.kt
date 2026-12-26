package design.halleluja.knightloader.navigationbar

import android.graphics.Color
import android.os.Build
import androidx.core.view.WindowInsetsControllerCompat
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/**
 * Gives Android's navigation bar the app's own light or dark look, which can
 * differ from the phone's. React Native reads the phone's once, when the
 * activity starts.
 */
class NavigationBarModule : Module() {
  @Volatile
  private var light: Boolean? = null

  override fun definition() = ModuleDefinition {
    Name("KnightNavigationBar")

    OnActivityEntersForeground {
      draw()
    }

    Function("setLight") { value: Boolean ->
      light = value
      draw()
    }
  }

  // Below Android 8 the buttons are always light, on a dark bar. Below 10 the
  // bar has a colour of its own, picked for the phone's look.
  private fun draw() {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
    val light = light ?: return
    val activity = appContext.currentActivity ?: return
    activity.runOnUiThread {
      val window = activity.window
      @Suppress("DEPRECATION")
      window.navigationBarColor = Color.TRANSPARENT
      WindowInsetsControllerCompat(window, window.decorView).isAppearanceLightNavigationBars = light
    }
  }
}
