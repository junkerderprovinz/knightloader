package design.halleluja.knightloader.lockpicture

import android.graphics.Color
import expo.modules.kotlin.Promise
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import io.github.junkerderprovinz.glimstone.GlimSignInScene

class LockPictureModule : Module() {
  override fun definition() = ModuleDefinition {
    Name("KnightLockPicture")

    View(LockPictureView::class) {
      Prop("scene") { view: LockPictureView, id: String -> view.scene = GlimSignInScene.of(id) }
      Prop("dark") { view: LockPictureView, dark: Boolean -> view.dark = dark }
      Prop("ground") { view: LockPictureView, colour: String -> view.ground = Color.parseColor(colour) }
      Prop("reach") { view: LockPictureView, reach: Float -> view.reach = reach }
      OnViewDidUpdateProps { view: LockPictureView -> view.show() }

      AsyncFunction("form") { view: LockPictureView, left: Float, top: Float -> view.form(left, top) }
      AsyncFunction("point") { view: LockPictureView, x: Float, y: Float -> view.point(x, y) }
      AsyncFunction("lift") { view: LockPictureView -> view.lift() }
      AsyncFunction("strike") { view: LockPictureView -> view.strike() }
      AsyncFunction("refuse") { view: LockPictureView -> view.refuse() }
      AsyncFunction("leave") { view: LockPictureView, promise: Promise -> view.leave { promise.resolve() } }
    }

    View(LockStillView::class) {
      Name("LockStill")

      Prop("scene") { view: LockStillView, id: String -> view.scene = GlimSignInScene.of(id) }
      Prop("dark") { view: LockStillView, dark: Boolean -> view.dark = dark }
      Prop("ground") { view: LockStillView, colour: String -> view.ground = Color.parseColor(colour) }
      Prop("surface") { view: LockStillView, colour: String -> view.surface = Color.parseColor(colour) }
      Prop("ink") { view: LockStillView, colour: String -> view.ink = Color.parseColor(colour) }
      Prop("accent") { view: LockStillView, colour: String -> view.accent = Color.parseColor(colour) }
      OnViewDidUpdateProps { view: LockStillView -> view.paint() }
    }

    View(LockLogoView::class) {
      Name("LockLogo")

      AsyncFunction("refuse") { view: LockLogoView -> view.refuse() }
    }
  }
}
