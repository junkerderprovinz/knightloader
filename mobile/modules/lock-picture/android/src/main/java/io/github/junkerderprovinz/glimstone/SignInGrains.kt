package io.github.junkerderprovinz.glimstone

import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.RadialGradient
import android.graphics.Shader
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.exp
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt
import kotlin.math.sin

/** The logo out of thousands of loose grains, as grains.ts in the core. A finger blows them apart, and every touch of the button sends a wave through them. */
internal class GrainsPainter(private val mark: GlimSignInMark) : SignInPainter {
    // A grain is one place in each of these lists. The settled ones come first, sorted by colour, the loose ones after them.
    private var count = 0
    private var settled = 0
    private var x = FloatArray(0)
    private var y = FloatArray(0)
    private var vx = FloatArray(0)
    private var vy = FloatArray(0)
    private var u = FloatArray(0)
    private var v = FloatArray(0)
    private var own = FloatArray(0)
    private var colour = IntArray(0)
    private var points = FloatArray(0)
    private var rows = 0

    private val ink = Paint().apply { strokeCap = Paint.Cap.SQUARE }
    private val glow = Paint()

    override fun lay(f: SignInFrame) {
        val n = ((if (f.phone) 156 else 164) * mark.grow).roundToInt()
        if (n == rows) return
        rows = n
        val pixels = IntArray(n * n)
        mark.picture(n).getPixels(pixels, 0, n, 0, 0, n, n)
        val solid = pixels.indices.filter { pixels[it] ushr 24 >= 130 }
        // Few shades, so that most grains share the colour of the one before them.
        fun shade(i: Int) = (pixels[i] and 0xF8F8F8) or OPAQUE
        val order = solid.sortedBy(::shade) + solid.filter { rand(it * 4) < LOOSE }
        settled = solid.size
        count = order.size
        x = FloatArray(count)
        y = FloatArray(count)
        vx = FloatArray(count)
        vy = FloatArray(count)
        u = FloatArray(count) { order[it] % n / n.toFloat() - 0.5f }
        v = FloatArray(count) { order[it] / n / n.toFloat() - 0.5f }
        own = FloatArray(count) { rand(order[it] * 4) }
        colour = IntArray(count) { shade(order[it]) }
        points = FloatArray(count * 2)
        for (i in 0 until count) {
            val a = rand(order[i] * 4 + 1)
            val b = rand(order[i] * 4 + 2)
            x[i] = if (f.phone) a * f.w else -60 - a * f.w * 0.6f
            y[i] = if (f.phone) -40 - b * f.h * 0.7f else b * f.h
        }
    }

    override fun paint(canvas: Canvas, f: SignInFrame) {
        val wideGlow = f.r * 2.4f
        val middle = if (f.dark) mark.colours[2].fade(0.34f) else mark.colours[3].fade(0.26f)
        glow.shader = RadialGradient(f.x, f.y, wideGlow, middle, mark.colours[2].fade(0f), Shader.TileMode.CLAMP)
        glow.alpha = ((1 - smooth(0.4f, 1f, f.away)) * 255).roundToInt()
        canvas.drawRect(0f, 0f, f.w, f.h, glow)

        for (i in 0 until count) move(i, f)

        val side = f.r * 2 * mark.grow / rows
        // A grain is a little larger than its cell, so the logo shows no grid.
        ink.strokeWidth = side * 1.3f
        if (f.away == 0f) drawSettled(canvas, side * 0.65f)
        for (i in (if (f.away == 0f) settled else 0) until count) {
            val t = if (i < settled) 0f else stream(i, f)
            val width = if (i < settled) side * 1.3f else side * (1.05f - t * 0.6f)
            val left = if (f.away == 0f) 1f else 1 - smooth(0.35f + own[i] * 0.3f, 1.1f, f.away)
            if (left <= 0f) continue
            ink.color = colour[i].fade((1 - t) * left)
            ink.strokeWidth = width
            canvas.drawPoint(x[i] + width / 2, y[i] + width / 2, ink)
        }
    }

    /** Draws the grains at rest with one call for each colour. */
    private fun drawSettled(canvas: Canvas, half: Float) {
        var from = 0
        while (from < settled) {
            var to = from
            while (to < settled && colour[to] == colour[from]) {
                points[to * 2] = x[to] + half
                points[to * 2 + 1] = y[to] + half
                to++
            }
            ink.color = colour[from]
            canvas.drawPoints(points, from * 2, (to - from) * 2, ink)
            from = to
        }
    }

    /** How far loose grain [i] has come on its slow stream, which leaves the logo and starts again. */
    private fun stream(i: Int, f: SignInFrame) = (f.s * (0.07f + own[i]) + own[i] * 90) % 1

    private fun move(i: Int, f: SignInFrame) {
        val q = own[i]
        val size = f.r * 2 * mark.grow
        val homeX = f.x + u[i] * size
        val homeY = f.y + v[i] * size
        var toX = homeX
        var toY = homeY
        if (i >= settled) {
            val t = stream(i, f)
            val run = t * t * if (f.phone) min(f.h * 0.3f, f.wall - homeY) else min(f.w * 0.34f, f.wall - homeX)
            val weave = sin(t * (if (f.phone) 9 else 7) + q * 99) * (if (f.phone) 34 else 60) * t
            toX += if (f.phone) weave else run
            toY += if (f.phone) run else weave
            if (t < 0.02f) {
                x[i] = homeX
                y[i] = homeY
            }
        }
        if (f.still) {
            x[i] = toX
            y[i] = toY
            return
        }

        val dt = f.dt
        val falling = f.bad < 0.75f
        if (f.away > 0f) {
            val wind = 2600 * (0.4f + q * 12 % 1) * min(1f, f.away * 2.4f)
            vx[i] += ((if (f.phone) 0f else wind) + sin(y[i] * 0.02f + f.s * 5) * 900) * dt
            vy[i] += ((if (f.phone) wind else 0f) + cos(x[i] * 0.02f + f.s * 4) * 900) * dt
        } else if (falling) {
            vy[i] += (525 + q * 3150) * dt
        } else {
            val pull = 60 * min(1f, f.s / 1.4f)
            vx[i] += (toX - x[i]) * pull * dt
            vy[i] += (toY - y[i]) * pull * dt
        }
        if (f.touched && f.away == 0f) {
            val dx = x[i] - f.touchX
            val dy = y[i] - f.touchY
            val near = max(1f, hypot(dx, dy))
            val wide = f.r * 0.42f
            if (near < wide) {
                val push = (1 - near / wide) * 9000 * f.reach * dt / near
                vx[i] += (dx - dy * 0.5f) * push
                vy[i] += (dy + dx * 0.5f) * push
            }
        }
        if (f.struck < 0.7f) {
            val dx = x[i] - f.x
            val dy = y[i] - f.y
            val far = max(1f, hypot(dx, dy))
            val push = max(0f, 1 - abs(far - f.struck * f.r * 3.4f) / 34) * 5200 * dt / far
            vx[i] += dx * push
            vy[i] += dy * push
        }
        val damp = exp(-dt * if (f.away > 0f) 0.6f else 7f)
        vx[i] *= damp
        vy[i] *= damp
        x[i] += vx[i] * dt
        y[i] += vy[i] * dt
        if (falling && y[i] > f.h - 4) {
            y[i] = f.h - 4
            vy[i] = 0f
        }
    }

    private companion object {
        /** The share of grains that never settle. */
        const val LOOSE = 0.075f
        const val OPAQUE = 0xFF shl 24
    }
}
