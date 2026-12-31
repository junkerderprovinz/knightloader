package design.halleluja.knightloader.lockpicture

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Color
import android.view.WindowManager
import expo.modules.kotlin.AppContext
import expo.modules.kotlin.views.ExpoView
import io.github.junkerderprovinz.glimstone.GlimSignInPage
import io.github.junkerderprovinz.glimstone.GlimSignInScene
import io.github.junkerderprovinz.glimstone.GlimSignInSceneView

/**
 * LockPictureView is GlimStone's sign-in picture over the whole of the lock's
 * window, which src/lock/LockScreen.tsx lays the name and the button on.
 * Lengths come in dp and the picture takes pixels.
 */
@SuppressLint("ViewConstructor")
class LockPictureView(context: Context, appContext: AppContext) : ExpoView(context, appContext) {
  override val shouldUseAndroidLayout = true

  var scene = GlimSignInScene.Default
  var dark = true
  var ground = Color.BLACK
  var reach = 0f

  private val picture = GlimSignInSceneView(context)
  private val mark = lockMark(context)
  private val density = resources.displayMetrics.density

  init {
    addView(picture, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
  }

  fun show() = picture.show(scene, mark, GlimSignInPage(dark, ground), reach)

  fun form(left: Float, top: Float) = picture.form(left * density, top * density)

  fun point(x: Float, y: Float) = picture.point(x * density, y * density)

  fun lift() = picture.lift()

  fun strike() = picture.strike()

  fun refuse() = picture.refuse()

  /** Opens the picture, lets touches through to the app at once and calls [gone] when nothing is left over it. */
  fun leave(gone: () -> Unit) {
    letThrough()
    picture.leave(gone)
  }

  // Android gives a touch to the topmost window whatever its views answer, so
  // the window itself has to step aside.
  private fun letThrough() {
    val window = rootView
    val params = window.layoutParams as? WindowManager.LayoutParams ?: return
    params.flags = params.flags or
      WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE or
      WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE
    context.getSystemService(WindowManager::class.java).updateViewLayout(window, params)
  }
}
