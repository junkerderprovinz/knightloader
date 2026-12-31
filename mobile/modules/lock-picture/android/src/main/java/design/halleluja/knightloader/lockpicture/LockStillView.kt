package design.halleluja.knightloader.lockpicture

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Color
import android.widget.ImageView
import expo.modules.kotlin.AppContext
import expo.modules.kotlin.views.ExpoView
import io.github.junkerderprovinz.glimstone.GlimSignInPage
import io.github.junkerderprovinz.glimstone.GlimSignInScene
import io.github.junkerderprovinz.glimstone.glimSignInSketch
import java.util.concurrent.Executors

/** LockStillView is a still of one lock screen for the picker, painted at the view's width off the main thread. */
@SuppressLint("ViewConstructor")
class LockStillView(context: Context, appContext: AppContext) : ExpoView(context, appContext) {
  override val shouldUseAndroidLayout = true

  var scene = GlimSignInScene.Default
  var dark = true
  var ground = Color.BLACK
  var surface = Color.BLACK
  var ink = Color.WHITE
  var accent = Color.WHITE

  private val image = ImageView(context).apply { scaleType = ImageView.ScaleType.CENTER_CROP }
  private var asked = 0

  init {
    addView(image, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
  }

  fun paint() {
    val across = width
    if (across == 0) return
    val turn = ++asked
    val scene = scene
    val page = GlimSignInPage(dark, ground)
    val surface = surface
    val ink = ink
    val accent = accent
    painter.execute {
      val still = glimSignInSketch(scene, lockMark(context), page, surface, ink, accent, across)
      post { if (turn == asked) image.setImageBitmap(still) }
    }
  }

  override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
    super.onSizeChanged(w, h, oldw, oldh)
    if (w != oldw) paint()
  }

  private companion object {
    val painter = Executors.newSingleThreadExecutor()
  }
}
