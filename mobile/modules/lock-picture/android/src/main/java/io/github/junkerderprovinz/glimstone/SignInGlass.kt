package io.github.junkerderprovinz.glimstone

import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.PointF
import android.graphics.Shader
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.exp
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow
import kotlin.math.roundToInt
import kotlin.math.sin

/** Leaded glass around the logo, as glass.ts in the core: a rose window whose light wanders and which comes apart towards the form. */
internal class GlassPainter(colours: List<Int>) : SignInPainter {
    // Without the metal at the end, which would turn blue panes green.
    private val cool = colours.take(4) + mix(colours[3], Color.WHITE, 0.45f)

    /** One pane, its outline around its own middle. [tone] is how bright it is by itself, [far] how far it lies from the rim of the middle pane. */
    private class Pane(val outline: Path, val x: Float, val y: Float, val tone: Float, val far: Float, val own: Float, val size: Float, val ramp: List<Int>) {
        // Hand-made glass runs from a lit corner to a deeper one.
        val relief = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            val dx = sin((own * 2 - 1) * 3) * size
            val dy = -cos((own * 2 - 1) * 3) * size
            val lit = intArrayOf(Color.WHITE.fade(0.16f + tone * 0.12f), Color.TRANSPARENT, Color.BLACK.fade(0.26f))
            shader = LinearGradient(dx, dy, -dx, -dy, lit, floatArrayOf(0f, 0.55f, 1f), Shader.TileMode.CLAMP)
        }
    }

    private val panes = mutableListOf<Pane>()
    private val fill = Paint(Paint.ANTI_ALIAS_FLAG)
    private val lead = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 3f
        strokeJoin = Paint.Join.ROUND
    }

    override fun lay(f: SignInFrame) {
        val step = max(54f, min(f.w, f.h) / 8.5f)
        val end = maxOf(hypot(f.x, f.y), hypot(f.w - f.x, f.y), hypot(f.x, f.h - f.y), hypot(f.w - f.x, f.h - f.y)) + step
        fun on(r: Float, a: Float) = PointF(f.x + sin(a) * r, f.y - cos(a) * r)
        panes.clear()
        fun add(tone: Float, vararg shape: PointF) {
            val x = shape.map { it.x }.average().toFloat()
            val y = shape.map { it.y }.average().toFloat()
            if (x < -step * 2 || x > f.w + step * 2 || y < -step * 2 || y > f.h + step * 2) return
            val seed = rand(panes.size + 9)
            val far = hypot(x - f.x, y - f.y) - f.r
            val outline = Path().apply {
                shape.forEachIndexed { i, c -> if (i == 0) moveTo(c.x - x, c.y - y) else lineTo(c.x - x, c.y - y) }
                close()
            }
            panes += Pane(outline, x, y, tone, far, seed, shape.maxOf { hypot(it.x - x, it.y - y) }, if (far / f.r < 0.22f + seed * 0.42f) METAL else cool)
        }

        // Three kinds of ring take turns. Each ring's lead lines meet the next one's, so the count only
        // doubles where the panes would grow too wide.
        var count = max(12, (f.r * TURN / step / 4).roundToInt() * 4)
        var k = 0
        var r = f.r
        while (r < end) {
            val kind = k % 3
            val outer = r + step * floatArrayOf(0.62f, 1.4f, 0.75f)[kind]
            val mid = (r + outer) / 2
            val width = TURN / count
            val cut = outer * width > step * 1.5f
            for (i in 0 until count) {
                val a = i * width
                val l = a - width / 2
                val e = a + width / 2
                val more = rand(k * 31 + i * 7) * 0.12f
                if (kind == 1) {
                    val west = on(mid, a - width * 0.3f)
                    val east = on(mid, a + width * 0.3f)
                    add(0.95f + more, on(r, a), east, on(outer, a), west)
                    add(0.12f + more, on(r, l), on(r, a), west, on(mid, l))
                    add(0.12f + more, on(r, a), on(r, e), on(mid, e), east)
                    add(0.4f + more, on(mid, l), west, on(outer, a), on(outer, l))
                    add(0.4f + more, east, on(mid, e), on(outer, e), on(outer, a))
                } else if (kind == 2 && cut) {
                    add(0.3f + more, on(r, l), on(r, a), on(outer, a), on(outer, l))
                    add(0.64f + more, on(r, a), on(r, e), on(outer, e), on(outer, a))
                } else if (kind == 2) {
                    add((if (i % 2 == 1) 0.3f else 0.64f) + more, on(r, l), on(r, a), on(r, e), on(outer, e), on(outer, a), on(outer, l))
                } else {
                    add(0.62f + more, on(r, l), on(r, a), on(r, e), on(outer, a))
                    add(0.05f + more, on(r, e), on(outer, a), on(outer, e), on(outer, a + width))
                }
            }
            r = outer
            if (kind == 2 && cut) count *= 2
            k++
        }
    }

    override fun paint(canvas: Canvas, f: SignInFrame) {
        val s = f.s
        val wide = hypot(f.w, f.h) / 2
        val beam = max(f.w, f.h) * 0.36f
        val red = unit(1 - f.bad / 0.9f) * 0.65f
        val sunX = f.w * (0.5f + 0.42f * sin(s * 0.23f))
        val sunY = f.h * (0.42f + 0.36f * cos(s * 0.31f))
        val moonX = f.w * (0.5f + 0.45f * cos(s * 0.17f + 2))
        val moonY = f.h * (0.5f + 0.4f * sin(s * 0.21f + 1))
        for (q in panes) {
            val come = if (f.still) 1f else easeOut((s - 0.05f - q.far / wide * 0.7f) / 0.55f)
            val gone = if (f.away > 0f) unit((f.away - q.far / wide * 0.38f) / 0.75f).pow(2) else 0f
            // How far the pane has come loose towards the form, 0 to 1.
            val l = smooth(f.wall * 0.655f, f.wall * 0.985f, if (f.phone) q.y + (q.own - 0.5f) * 0.09f * f.h else q.x + (q.own - 0.5f) * 0.09f * f.w)
            if (come == 0f || l >= 1f || gone >= 1f) continue
            fun near(x: Float, y: Float, r: Float) = exp(-((q.x - x).pow(2) + (q.y - y).pow(2)) / (r * r))
            var light = 0.02f + q.tone * 0.56f + near(sunX, sunY, beam) * 0.45f + near(moonX, moonY, beam * 0.8f) * 0.3f + sin(s * 0.9f + q.tone * 30) * 0.03f
            if (f.touched) light += near(f.touchX, f.touchY, 150f) * 0.4f * f.reach
            light += exp(-((q.far - f.struck * 900) / 90).pow(2)) * 0.5f * max(0f, 1 - f.struck)
            val step = min(0.999f, unit(light * 0.9f)) * (q.ramp.size - 1)
            val low = step.toInt()
            val colour = mix(mix(q.ramp[low], q.ramp[low + 1], step - low), RED, red * near(f.x, f.y, wide))

            val turn = q.own * 2 - 1
            val sway = l * sin(s * 0.8f + turn * 9)
            val scale = (1 - gone * 0.75f) * (0.3f + 0.7f * come) * (1 - l * 0.62f)
            val x = q.x + (q.x - f.x) * gone * 1.5f + l * (24 + turn * 40) + sway * 5
            val y = q.y + (q.y - f.y) * gone * 1.5f + l * turn * 36 + sway * 7
            // A shard that drifts towards the form is gone before it gets there.
            val edge = (if (f.phone) y else x) + q.size * scale
            val alpha = come * (1 - gone) * (1 - l * l * 0.7f) * if (f.away > 0f) 1f else unit((f.wall - edge) / 60)
            if (alpha <= 0f) continue
            canvas.save()
            canvas.translate(x, y)
            canvas.rotate(Math.toDegrees((turn * (gone * 2.4f + (1 - come) * 0.9f + l * 1.1f) + sway * 0.05f).toDouble()).toFloat())
            canvas.scale(scale, scale)
            fill.color = colour.fade(alpha)
            canvas.drawPath(q.outline, fill)
            q.relief.alpha = (alpha * 255).roundToInt()
            canvas.drawPath(q.outline, q.relief)
            lead.color = LEAD.fade(alpha)
            canvas.drawPath(q.outline, lead)
            canvas.restore()
        }
    }

    private companion object {
        const val TURN = 2 * PI.toFloat()

        /** Bronze to pale gold, the logos' metal, for the panes around the logo. */
        val METAL = listOf(Color.rgb(74, 46, 18), Color.rgb(130, 88, 36), Color.rgb(190, 136, 52), Color.rgb(230, 188, 89), Color.rgb(250, 222, 156))
        val RED = Color.rgb(170, 38, 40)
        val LEAD = Color.rgb(16, 17, 20)
    }
}
