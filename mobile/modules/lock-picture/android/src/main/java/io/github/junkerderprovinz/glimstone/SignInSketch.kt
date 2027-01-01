package io.github.junkerderprovinz.glimstone

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RectF

/** The size a small picture is laid out for, a short phone. */
internal const val SKETCH_W = 320f
internal const val SKETCH_H = 460f

/**
 * One still picture of a lock screen, [width] pixels wide, for a picker: the
 * scene with the app's own logo and the form hinted at. The colours are the
 * page's own as ARGB numbers.
 */
fun glimSignInSketch(scene: GlimSignInScene, mark: GlimSignInMark, page: GlimSignInPage, surface: Int, text: Int, accent: Int, width: Int): Bitmap {
    val scale = width / SKETCH_W
    val out = Bitmap.createBitmap(width, (SKETCH_H * scale).toInt(), Bitmap.Config.ARGB_8888)
    val canvas = Canvas(out)
    val paint = Paint(Paint.ANTI_ALIAS_FLAG)
    canvas.drawColor(page.ground)
    canvas.scale(scale, scale)
    fun bar(x: Float, y: Float, w: Float, h: Float, colour: Int, round: Float) {
        paint.color = colour
        canvas.drawRoundRect(RectF(x, y, x + w, y + h), round, round, paint)
    }

    val top: Float
    if (scene == GlimSignInScene.Plain) {
        top = 230f
        bar(24f, 80f, 272f, 300f, surface, 20f)
        val side = 96 * mark.grow
        val logo = mark.picture((side * scale).toInt())
        canvas.drawBitmap(logo, null, RectF(160 - side / 2, 150 - side / 2, 160 + side / 2, 150 + side / 2), Paint(Paint.FILTER_BITMAP_FLAG))
    } else {
        top = 300f
        val place = signInPlace(scene, SKETCH_W, SKETCH_H, 24f, top, mark.grow)
        val frame = SignInFrame().apply {
            w = place.w
            h = place.h
            x = place.x
            y = place.y
            r = place.r
            wall = place.wall
            dark = page.dark
            ground = page.ground
            s = ARRIVED
            reach = 0f
        }
        val painter = signInPainter(scene, mark)
        painter.lay(frame)
        painter.paint(canvas, frame)
        SignInLogo(scene, mark, scale).paint(canvas, frame)
    }
    bar(80f, top, 160f, 28f, mix(page.ground, text, 0.8f), 8f)
    bar(100f, top + 46, 120f, 10f, mix(page.ground, text, 0.4f), 5f)
    bar(44f, top + 78, 232f, 46f, accent, 12f)
    return out
}
