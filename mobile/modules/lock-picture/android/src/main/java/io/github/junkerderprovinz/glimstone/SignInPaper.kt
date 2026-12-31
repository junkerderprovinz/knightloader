package io.github.junkerderprovinz.glimstone

import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PorterDuff
import android.graphics.RadialGradient
import android.graphics.RectF
import android.graphics.Shader
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.ceil
import kotlin.math.cos
import kotlin.math.exp
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow
import kotlin.math.sin
import kotlin.math.sqrt

/** Sheets of cut paper, one behind the other, as paper.ts in the core. Each hangs on its own spring and slides away from the finger by itself. */
internal class PaperPainter(private val colours: List<Int>) : SignInPainter {
    private class Sheet {
        var x = 0f
        var y = 0f
        var grow = 0f
        var turn = 0f
        var vx = 0f
        var vy = 0f
        var vgrow = 0f
        var vturn = 0f

        /** The sheet's shadow in small. Each has its own, since a frame is drawn after all of them were painted. */
        var shadow: Bitmap? = null
    }

    private val hung = List(SHEETS) { Sheet() }
    private var hover = 0f
    private var leanX = 0f
    private var leanY = 0f
    private var stretch = 1f

    private val fill = Paint(Paint.ANTI_ALIAS_FLAG)
    private val soft = Paint(Paint.ANTI_ALIAS_FLAG)
    private val picture = Paint(Paint.FILTER_BITMAP_FLAG)

    /** How far out the edge of a sheet lies, in radii of the innermost. [t] runs from 0 at the logo to 1. */
    private fun edge(t: Float) = 1 + (t * 1.35f + t * t * 0.45f) * stretch

    // On a tall page the sheets spread further, so that they still run out of the picture.
    override fun lay(f: SignInFrame) {
        stretch = max(1f, (hypot(f.x, f.y) * 1.1f / f.r - 1) / (OUT - 1))
    }

    private fun swing(f: SignInFrame) {
        if (f.still) return
        val px = if (f.touched) (f.touchX - f.x) / f.r else 0f
        val py = if (f.touched) (f.touchY - f.y) / f.r else 0f
        val away = max(0.001f, hypot(px, py))
        val over = if (f.touched) 1 - smooth(1.9f, 3f, away) else 0f
        // The sheets follow the finger with some weight, and sway a little without one.
        val go = 1 - exp(-f.dt * 5.5f)
        hover += (over - hover) * go
        leanX += ((if (f.touched) px else sin(f.s * 0.4f) * 0.5f) - leanX) * go
        leanY += ((if (f.touched) py else cos(f.s * 0.33f) * 0.5f) - leanY) * go
        val lean = max(0.001f, hypot(leanX, leanY))
        val slide = min(1.6f, lean) * 0.13f * f.reach / lean
        // The innermost sheet frames the logo, and the logo lies still.
        for (i in 1 until SHEETS) {
            val q = hung[i]
            val t = i / (SHEETS - 1f)
            val side = if (i % 2 == 1) 1 else -1
            val middle = (edge(t) + edge(min(1f, t + 1 / (SHEETS - 1f)))) / 2 * (1 + hover * 0.3f)
            // The sheet under the finger goes furthest, its neighbours less and to the other side.
            val close = over * exp(-((away - middle) / 0.34f).pow(2)) * f.reach
            val push = close * 0.34f * min(1f, 0.35f + t) / away
            val aside = side * over * f.reach * (0.07f + t * 0.12f) / away
            val drift = 0.012f + t * 0.03f
            val stiff = 70 - t * 44 - (i % 3) * 7
            val drag = sqrt(stiff) * 1.15f
            val x = -leanX * slide * t + px * push - py * aside + sin(f.s * 0.5f + i * 2.1f) * drift
            val y = -leanY * slide * t + py * push + px * aside + cos(f.s * 0.43f + i * 1.7f) * drift
            val grow = hover * f.reach * (0.03f + t * 0.55f) + close * 0.16f
            val turn = side * (over * f.reach * 0.16f + close * 0.3f)
            q.vx += ((x - q.x) * stiff - q.vx * drag) * f.dt
            q.vy += ((y - q.y) * stiff - q.vy * drag) * f.dt
            q.vgrow += ((grow - q.grow) * stiff - q.vgrow * drag) * f.dt
            q.vturn += ((turn - q.turn) * stiff - q.vturn * drag) * f.dt
            q.x += q.vx * f.dt
            q.y += q.vy * f.dt
            q.grow += q.vgrow * f.dt
            q.turn += q.vturn * f.dt
        }
    }

    /** The outline of the hole in sheet [i], [more] wider. */
    private fun hole(f: SignInFrame, i: Int, hurt: Float, more: Float = 0f): Path {
        val q = hung[i]
        val t = i / (SHEETS - 1f)
        val come = if (f.still) 1f else easeOut((f.s - 0.1f - (1 - t) * 0.5f) / 1.1f)
        val out = if (f.away > 0f) max(0f, f.away - (SHEETS - 1 - i) * 0.035f).pow(2.4f) * hypot(f.w, f.h) * 1.7f else 0f
        val lobes = 3 + i % 3
        val uneven = 0.022f + t * 0.055f
        val spin = f.s * (if (i % 2 == 1) 0.04f else -0.034f) + i * 1.9f + q.turn
        val wave = max(0f, 1 - abs(f.struck * 11 - i) / 1.8f) * 0.04f
        val radius = f.r * (edge(t) + q.grow) * (0.15f + come * 0.85f) * (1 + wave - hurt * 0.09f * (1 - t * 0.4f))
        val dx = q.x * f.r
        val dy = q.y * f.r
        val lean = max(0.001f, hypot(leanX, leanY))
        val swell = min(1f, lean) * hover * 0.3f * sin(PI.toFloat() * min(1f, t * 0.75f + 0.12f))
        val room = ((if (f.phone) f.wall - f.y else f.wall - f.x) * 0.88f - max(0f, if (f.phone) dy else dx)) * (0.9f + t * 0.1f)
        val path = Path()
        for (j in 0..POINTS) {
            val a = j * TURN / POINTS
            val x = cos(a)
            val y = sin(a)
            var r = radius * (1 + max(0f, (x * leanX + y * leanY) / lean).pow(3) * swell)
            // Towards the form the sheets come to rest before it, on every other side they run out of the
            // picture. The innermost stays round, so that the logo stands in its middle.
            val to = if (f.phone) y else x
            if (i > 0 && to > 0) r /= (1 + (r / max(1f, room / to)).pow(4)).pow(0.25f)
            r = r * (1 + uneven * sin(a * lobes + spin * lobes) + uneven * 0.45f * sin(a * 2 - spin * 2)) + out + more
            val atX = f.x + dx + x * r
            val atY = f.y + dy + y * r
            if (j == 0) path.moveTo(atX, atY) else path.lineTo(atX, atY)
        }
        path.close()
        return path
    }

    override fun paint(canvas: Canvas, f: SignInFrame) {
        swing(f)
        val (c0, c1, c2, c3, c4) = colours
        val hurt = if (f.bad < 0.9f) sin(f.bad / 0.9f * PI.toFloat()) else 0f
        val shade = mix(c0, Color.BLACK, if (f.dark) 0.72f else 0.15f)
        val light = if (f.dark) Color.rgb(250, 245, 233) else Color.rgb(255, 253, 247)
        val ramp = if (f.dark) listOf(c3, c2, c1, mix(c0, f.ground, 0.25f)) else listOf(mix(c2, c3, 0.4f), c3, mix(c3, f.ground, 0.5f), mix(c3, f.ground, 0.82f))

        val lamp = 1 - smooth(0f, 0.5f, f.away)
        fill.shader = RadialGradient(
            f.x, f.y, f.r * 1.2f,
            intArrayOf(light.fade(lamp), light.fade(lamp), mix(light, GOLD, 0.42f).fade(lamp)), floatArrayOf(0f, 0.6f, 1f), Shader.TileMode.CLAMP,
        )
        canvas.drawPath(hole(f, 0, hurt), fill)

        val wide = ceil(f.w / SMALL).toInt()
        val high = ceil(f.h / SMALL).toInt()
        val near = f.r / 270
        val span = f.r * 2.6f
        val page = RectF(-90f, -90f, f.w + 90, f.h + 90)
        for (i in 0 until SHEETS) {
            val t = i / (SHEETS - 1f)
            val last = i == SHEETS - 1
            val step = max(0f, (i - 1) / (SHEETS - 3f)) * 3
            val low = min(2, step.toInt())
            // The outermost sheet is the page itself, so the form stands on its ground.
            val plain = when {
                last -> f.ground
                i > 0 -> mix(ramp[low], ramp[low + 1], unit(step - low))
                else -> mix(c4, Color.rgb(255, 244, 214), if (f.dark) 0.1f else 0.3f)
            }
            val tone = mix(plain, RED, hurt * 0.55f)
            val own = hole(f, i, hurt)
            val whole = Path().apply {
                fillType = Path.FillType.EVEN_ODD
                addRect(page, Path.Direction.CW)
                addPath(own)
            }

            val q = hung[i]
            val small = q.shadow?.takeIf { it.width == wide && it.height == high }
                ?: Bitmap.createBitmap(wide, high, Bitmap.Config.ARGB_8888).also { q.shadow = it }
            val shadow = Canvas(small)
            shadow.drawColor(Color.TRANSPARENT, PorterDuff.Mode.CLEAR)
            cast(shadow, whole, 7f, 3f, shade.fade(if (f.dark) 0.55f else 0.2f), near)
            cast(shadow, whole, 34 + t * 26, 12 + t * 10, shade.fade(if (f.dark) 0.62f else 0.3f), near)
            canvas.save()
            canvas.clipPath(own)
            canvas.drawBitmap(small, null, RectF(0f, 0f, wide * SMALL, high * SMALL), picture)
            canvas.restore()

            // The next sheet covers the rest, so only what shows inside its hole needs paint.
            val seen = if (last) whole else own.apply {
                fillType = Path.FillType.EVEN_ODD
                addPath(hole(f, i + 1, hurt, 3f))
            }
            fill.shader = if (last) null else LinearGradient(
                f.x - span, f.y - span, f.x + span, f.y + span,
                intArrayOf(mix(tone, Color.WHITE, if (f.dark) 0.13f else 0.2f), tone, mix(tone, Color.BLACK, if (f.dark) 0.26f else 0.1f)), null, Shader.TileMode.CLAMP,
            )
            fill.color = tone
            canvas.drawPath(seen, fill)
        }
    }

    /** Casts the shadow of [shape] in small, which is soft without rings and cheap enough for every frame. */
    private fun cast(shadow: Canvas, shape: Path, width: Float, drop: Float, colour: Int, near: Float) {
        soft.color = colour
        // The canvas is scaled, and the blur with it.
        soft.maskFilter = blur(width / 3 * near * SMALL)
        shadow.save()
        shadow.translate(0f, drop / SMALL * near)
        shadow.scale(1 / SMALL, 1 / SMALL)
        shadow.drawPath(shape, soft)
        shadow.restore()
    }

    private companion object {
        const val SHEETS = 9
        const val POINTS = 120
        const val TURN = 2 * PI.toFloat()

        /** How far out the outermost sheet's edge lies, in radii of the innermost. */
        const val OUT = 2.8f

        /** How many times smaller the shadows are painted. */
        const val SMALL = 6f
        val GOLD = Color.rgb(242, 204, 118)
        val RED = Color.rgb(178, 38, 42)
    }
}
