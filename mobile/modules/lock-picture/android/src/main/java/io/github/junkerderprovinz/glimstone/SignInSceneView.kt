package io.github.junkerderprovinz.glimstone

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapShader
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ComposeShader
import android.graphics.LinearGradient
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.PorterDuff
import android.graphics.RadialGradient
import android.graphics.RectF
import android.graphics.Shader
import android.os.SystemClock
import android.view.View
import android.view.animation.PathInterpolator
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.exp
import kotlin.math.min
import kotlin.math.roundToInt
import kotlin.math.tan

/** The colours of the page a picture stands on, as ARGB numbers. */
class GlimSignInPage(val dark: Boolean, val ground: Int)

/**
 * The picture of a sign-in or lock screen, as `stageSignIn` in the core. It is
 * a plain Android view, so an app without Compose can host it too, such as a
 * React Native one. [GlimLockScreen] is the whole screen for Compose.
 *
 * The host lays its form over the view, says with [form] where that begins, and
 * passes on the finger ([point]), a press ([strike]), a refusal ([refuse]) and
 * the way into the app ([leave]).
 */
class GlimSignInSceneView(context: Context) : View(context) {
    private val density = resources.displayMetrics.density
    private val frame = SignInFrame()
    private var painter: SignInPainter? = null
    private var logo: SignInLogo? = null
    private var scene = GlimSignInScene.Plain
    private var mark: GlimSignInMark? = null
    private var formLeft = 0f
    private var formTop = 0f
    private var goal: SignInPlace? = null
    private var last = 0L
    private var quiet = 0f
    private var onGone: (() -> Unit)? = null

    init {
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
    }

    /** Sets what the view draws. [reach] is `signinReach` of the motion level, 0 for a still picture. */
    fun show(scene: GlimSignInScene, mark: GlimSignInMark?, page: GlimSignInPage, reach: Float) {
        frame.dark = page.dark
        frame.ground = page.ground
        if (scene != this.scene || mark !== this.mark || reach != frame.reach) {
            this.scene = scene
            this.mark = mark
            frame.reach = reach
            frame.s = if (frame.still) ARRIVED else 0f
            painter = if (mark == null || scene == GlimSignInScene.Plain) null else signInPainter(scene, mark)
            logo = if (mark == null) null else SignInLogo(scene, mark, density)
            frame.w = 0f
        }
        measurePlace()
    }

    /** Where the app's name and what follows it begin, in the view's pixels. */
    fun form(left: Float, top: Float) {
        formLeft = left / density
        formTop = top / density
        measurePlace()
    }

    /** The finger's place in the view's pixels. [lift] takes it away. */
    fun point(x: Float, y: Float) {
        frame.touched = true
        frame.touchX = x / density
        frame.touchY = y / density
        wake()
    }

    fun lift() {
        frame.touched = false
        wake()
    }

    /** Sends a small wave through the picture, for a key or a press of the button. */
    fun strike() {
        // A still picture is drawn again when its place changes and would show the wave for good.
        if (frame.still) return
        frame.struck = 0f
        wake()
    }

    fun refuse() {
        if (frame.still) return
        frame.bad = 0f
        wake()
    }

    /** Gives the app under the view free and calls [then] once it stands alone, at once where nothing moves. */
    fun leave(then: () -> Unit) {
        if (frame.still || painter == null) return then()
        frame.touched = false
        frame.away = 0.001f
        onGone = then
        wake()
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) = measurePlace()

    override fun onVisibilityAggregated(isVisible: Boolean) {
        super.onVisibilityAggregated(isVisible)
        if (isVisible) wake()
    }

    private fun wake() {
        quiet = 0f
        last = SystemClock.uptimeMillis()
        postInvalidateOnAnimation()
    }

    private fun measurePlace() {
        if (width == 0 || height == 0 || formTop == 0f || painter == null) return invalidate()
        val next = signInPlace(scene, width / density, height / density, formLeft, formTop, mark?.grow ?: 1f)
        goal = next
        if (frame.still || next.w != frame.w || next.h != frame.h) {
            frame.w = next.w
            frame.h = next.h
            frame.phone = next.phone
            frame.wall = next.wall
            stand(next.x, next.y, next.r)
        }
        wake()
    }

    private fun stand(x: Float, y: Float, r: Float) {
        frame.x = x
        frame.y = y
        frame.r = r
        painter?.lay(frame)
    }

    /** A form that grows or shrinks moves the picture over instead of making it jump. */
    private fun follow() {
        val to = goal ?: return
        val go = 1 - exp(-frame.dt * 7)
        frame.wall += (to.wall - frame.wall) * go
        if (maxOf(abs(to.x - frame.x), abs(to.y - frame.y), abs(to.r - frame.r)) > 0.3f) {
            stand(frame.x + (to.x - frame.x) * go, frame.y + (to.y - frame.y) * go, frame.r + (to.r - frame.r) * go)
        }
    }

    /** Moves the picture on by [dt] seconds. */
    internal fun tick(dt: Float) {
        frame.dt = dt.coerceIn(0f, 0.04f)
        quiet += frame.dt
        frame.s += frame.dt
        frame.struck = min(LONG_AGO, frame.struck + frame.dt)
        frame.bad = min(LONG_AGO, frame.bad + frame.dt)
        if (frame.away > 0f) frame.away += frame.dt
        follow()
        if (frame.away > opening()) onGone?.let {
            onGone = null
            post(it)
        }
    }

    private fun opening() = when (scene) {
        GlimSignInScene.Paper -> 1.3f
        GlimSignInScene.Glass -> 1.55f
        else -> 1.35f
    }

    override fun onDraw(canvas: Canvas) {
        val now = SystemClock.uptimeMillis()
        if (!frame.still) tick((now - last) / 1000f)
        last = now
        paint(canvas)
        if (!frame.still && painter != null && quiet < REST && frame.away < GONE) postInvalidateOnAnimation()
    }

    internal fun paint(canvas: Canvas) {
        // The app comes up behind the picture as it goes.
        canvas.drawColor(frame.ground.fade(1 - ARRIVE.getInterpolation(unit((frame.away - 0.35f) / 0.8f))))
        val painter = painter ?: return
        if (frame.w == 0f) return
        canvas.save()
        canvas.scale(density, density)
        painter.paint(canvas, frame)
        logo?.paint(canvas, frame)
        canvas.restore()
    }

    private companion object {
        /** A screen left open repaints for this long after the last touch, then stands still until the next. */
        const val REST = 180f

        /** By then every picture has left the screen. */
        const val GONE = 1.8f
    }
}

private val ARRIVE = PathInterpolator(0.16f, 1f, 0.3f, 1f)

/** The logo over the picture. The grains are the logo, so they bring none. */
internal class SignInLogo(private val scene: GlimSignInScene, private val mark: GlimSignInMark, private val density: Float) {
    private var size = 0
    private var parts = emptyList<Bitmap>()
    private val picture = Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG)
    private val shape = Paint(Paint.ANTI_ALIAS_FLAG)

    fun paint(canvas: Canvas, f: SignInFrame) {
        if (scene != GlimSignInScene.Paper && scene != GlimSignInScene.Glass) return
        val side = f.r * 2 * FILL * mark.grow
        val pixels = (side * density).roundToInt()
        if (pixels < 1) return
        // While the form moves the logo keeps its bitmaps and is only scaled.
        if (parts.isEmpty() || abs(pixels - size) > size * 0.04f) {
            size = pixels
            parts = if (scene == GlimSignInScene.Paper) List(mark.sheetCount) { mark.sheet(it, pixels) } else listOf(mark.picture(pixels))
        }
        if (scene == GlimSignInScene.Paper) sheets(canvas, f, side) else disc(canvas, f, side)
    }

    /** Each sheet of the logo is laid down on the one before, slips aside on a refusal and flies off on the way in. */
    private fun sheets(canvas: Canvas, f: SignInFrame, side: Float) {
        val outer = side * (1 + GlimSignInMark.ROOM * 2)
        parts.forEachIndexed { n, sheet ->
            var x = 0f
            var y = 0f
            var turn = 0f
            var scale = 1f
            var alpha = 1f
            val off = n - (parts.size - 1) / 2f
            val lay = (f.s - 0.55f - n * 0.17f) / 0.8f
            if (lay < 1) {
                val left = 1 - LAY.getInterpolation(unit(lay))
                val (fromX, fromY, from) = when {
                    n == parts.lastIndex -> Triple(0.01f, -0.34f, 4f)
                    n % 2 == 1 -> Triple(0.09f, -0.16f, 16f)
                    else -> Triple(-0.09f, -0.16f, -16f)
                }
                x = fromX * left
                y = fromY * left
                turn = from * left
                scale = 1 + 0.55f * left
                alpha = LAY.getInterpolation(unit(lay / 0.45f))
            }
            val slip = SLIP.getInterpolation(unit((f.bad - n * 0.035f) / 0.5f))
            if (slip > 0f && slip < 1f) {
                val by = off * f.reach
                turn += through(slip, by * 4, by * -2.4f)
                x += through(slip, by * 0.04f, 0f)
            }
            if (f.away > 0f) {
                val go = LIFT.getInterpolation(unit((f.away - (parts.lastIndex - n) * 0.055f) / 0.5f))
                y -= 0.06f * go
                turn += off * 9 * go
                scale *= 1 + (0.7f + n * 0.35f) * go
                alpha *= 1 - go
            }
            if (alpha <= 0f) return@forEachIndexed
            picture.alpha = (alpha * 255).roundToInt()
            canvas.save()
            canvas.translate(f.x + x * outer, f.y + y * outer)
            canvas.rotate(turn)
            canvas.scale(scale, scale)
            canvas.drawBitmap(sheet, null, RectF(-outer / 2, -outer / 2, outer / 2, outer / 2), picture)
            canvas.restore()
        }
    }

    /** A value that goes from 0 to [first] and [second] and back to 0. */
    private fun through(t: Float, first: Float, second: Float) = when {
        t < 0.3f -> first * t / 0.3f
        t < 0.6f -> first + (second - first) * (t - 0.3f) / 0.3f
        else -> second * (1 - t) / 0.4f
    }

    /** The disc with the gold rim, which grows in with the logo on it and flies past on the way in. */
    private fun disc(canvas: Canvas, f: SignInFrame, side: Float) {
        val grow = ARRIVE.getInterpolation(unit((f.s - 0.15f) / 0.8f))
        val past = PAST.getInterpolation(unit(f.away))
        val alpha = grow * (1 - PAST.getInterpolation(unit((f.away - 0.6f) / 0.4f)))
        if (alpha <= 0f) return
        val scale = (0.6f + 0.4f * grow) * (1 + 3.5f * past)
        val r = f.r
        canvas.save()
        canvas.translate(f.x, f.y)
        canvas.scale(scale, scale)
        if (alpha < 1f) canvas.saveLayerAlpha(-r - GLOW, -r - GLOW, r + GLOW, r + GLOW, (alpha * 255).roundToInt())

        val metal = mark.colours[4]
        val end = r + GLOW
        shape.style = Paint.Style.FILL
        shape.shader = RadialGradient(
            0f, 0f, end,
            intArrayOf(metal.fade(0.28f), metal.fade(0.28f), metal.fade(0.09f), metal.fade(0f)), floatArrayOf(0f, r / end, (r + GLOW / 2) / end, 1f), Shader.TileMode.CLAMP,
        )
        canvas.drawCircle(0f, 0f, end, shape)
        shape.shader = RadialGradient(0f, r * -0.24f, r * 1.36f, mix(f.ground, mark.colours[3], 0.18f), f.ground, Shader.TileMode.CLAMP)
        canvas.drawCircle(0f, 0f, r, shape)
        shape.shader = null
        shape.style = Paint.Style.STROKE
        shape.strokeWidth = 4f
        shape.color = RIM
        canvas.drawCircle(0f, 0f, r + 2, shape)

        val rise = ARRIVE.getInterpolation(unit((f.s - 0.45f) / 0.9f))
        val at = RectF(-side / 2, -side / 2, side / 2, side / 2)
        at.offset(0f, 18 * (1 - rise))
        picture.alpha = (rise * 255).roundToInt()
        canvas.drawBitmap(parts[0], null, at, picture)
        val shine = (f.s - 1.5f) / 1.7f
        if (shine > 0f && shine < 1f && f.away == 0f) glint(canvas, at, SHINE.getInterpolation(shine))

        if (alpha < 1f) canvas.restore()
        canvas.restore()
    }

    /** A band of light that runs over the logo once, [t] of its way. */
    private fun glint(canvas: Canvas, at: RectF, t: Float) {
        val side = at.width()
        val middle = at.left + side * (-1.26f + 3.52f * t)
        val lean = side * tan(15 * PI.toFloat() / 180) / 2
        val half = side * 0.27f
        val white = Color.WHITE
        val band = LinearGradient(
            middle - half, at.centerY() - lean * half / side, middle + half, at.centerY() + lean * half / side,
            intArrayOf(white.fade(0f), white.fade(0.6f), white.fade(0.8f), white.fade(0.6f), white.fade(0f)), floatArrayOf(0f, 0.44f, 0.5f, 0.56f, 1f), Shader.TileMode.CLAMP,
        )
        val logo = BitmapShader(parts[0], Shader.TileMode.CLAMP, Shader.TileMode.CLAMP)
        logo.setLocalMatrix(Matrix().apply { setRectToRect(RectF(0f, 0f, parts[0].width.toFloat(), parts[0].height.toFloat()), at, Matrix.ScaleToFit.FILL) })
        shape.style = Paint.Style.FILL
        shape.shader = ComposeShader(logo, band, PorterDuff.Mode.SRC_IN)
        shape.color = Color.BLACK.fade(0.55f)
        canvas.drawRect(at, shape)
        shape.shader = null
    }

    private companion object {
        /** How much of its place the logo fills. */
        const val FILL = 0.74f

        /** How far the light around the disc reaches. */
        const val GLOW = 90f
        val RIM = Color.rgb(200, 150, 63)
        val LAY = PathInterpolator(0.2f, 0.9f, 0.25f, 1.12f)
        val SLIP = PathInterpolator(0f, 0f, 0.58f, 1f)
        val LIFT = PathInterpolator(0.5f, 0f, 0.9f, 0.5f)
        val PAST = PathInterpolator(0.7f, 0f, 0.84f, 0f)
        val SHINE = PathInterpolator(0.42f, 0f, 0.58f, 1f)
    }
}
