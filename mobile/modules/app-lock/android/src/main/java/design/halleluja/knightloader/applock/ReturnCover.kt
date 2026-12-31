package design.halleluja.knightloader.applock

import android.app.Activity
import android.graphics.Color
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.Drawable
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.view.View
import android.view.inspector.WindowInspector

/**
 * ReturnCover hides the app when it comes back after a long absence. Android
 * draws the windows as they were left before JavaScript hears of the return,
 * so the cover goes on while the activity resumes, which is before that frame,
 * and stays until the lock is up and has been opened.
 */
internal class ReturnCover(private val activity: () -> Activity?) {
  private val main = Handler(Looper.getMainLooper())
  private val covered = mutableListOf<Pair<View, Drawable>>()
  private var after = 0L
  private var colour = Color.BLACK
  private var leftAt: Long? = null

  /** Covers a return after [ms] out of sight, or none for 0. */
  fun arm(ms: Long, colour: Int) {
    main.post {
      after = ms
      this.colour = colour
    }
  }

  fun left() {
    leftAt = SystemClock.elapsedRealtime()
  }

  fun back() {
    val away = SystemClock.elapsedRealtime() - (leftAt ?: return)
    leftAt = null
    if (after > 0 && away >= after) putOn()
  }

  fun takeOff() {
    main.post {
      for ((window, sheet) in covered) window.overlay.remove(sheet)
      covered.clear()
    }
  }

  private fun putOn() {
    for (window in windows()) {
      val sheet = ColorDrawable(colour)
      // Larger than any screen, so a turn of the phone uncovers nothing.
      sheet.setBounds(0, 0, 1 shl 14, 1 shl 14)
      window.overlay.add(sheet)
      covered += window to sheet
    }
  }

  // An open sheet is a window of its own above the activity's. Android before
  // 10 does not list them.
  private fun windows(): List<View> =
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
      WindowInspector.getGlobalWindowViews()
    } else {
      listOfNotNull(activity()?.window?.decorView)
    }
}
