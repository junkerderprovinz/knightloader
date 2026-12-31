package io.github.junkerderprovinz.glimstone

import android.graphics.Bitmap
import android.graphics.BlurMaskFilter
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.RectF
import com.caverock.androidsvg.SVG
import org.w3c.dom.Element
import java.io.StringWriter
import javax.xml.parsers.DocumentBuilderFactory
import javax.xml.transform.TransformerFactory
import javax.xml.transform.dom.DOMSource
import javax.xml.transform.stream.StreamResult
import kotlin.math.max
import kotlin.math.roundToInt

/**
 * What a sign-in or lock screen looks like, as `SignInScene` in the core. An
 * app stores the [id], which is the web's own word for it.
 */
enum class GlimSignInScene(val id: String) {
    Plain("plain"), Paper("paper"), Grains("grains"), Glass("glass");

    companion object {
        val Default = Grains

        /** A stored [id] as a scene, the default for anything else. */
        fun of(id: String?): GlimSignInScene = entries.find { it.id == id } ?: Default
    }
}

/**
 * The app's logo and colours for the sign-in screens, the same three things
 * `SignInMark` takes on the web. In [svg] the parts with `data-sheet="1"`,
 * `"2"` and so on are the paper sheets above the bottom one. [colours] are five
 * of the app's as `#rrggbb`, from the darkest to its brightest metal. [middle]
 * is the middle of the logo's body in the viewBox's units, the viewBox's own
 * without it.
 */
class GlimSignInMark(svg: String, colours: List<String>, middle: Pair<Float, Float>? = null) {
    internal val colours = colours.map(Color::parseColor)

    /** How much larger the box around the middled logo is than the logo's own. */
    internal val grow: Float

    private val whole: SVG
    private val sheets: List<SVG>

    init {
        require(colours.size == 5) { "a sign-in mark takes five colours, not ${colours.size}" }
        val root = DocumentBuilderFactory.newInstance().newDocumentBuilder().parse(svg.byteInputStream()).documentElement
        val (x, y, w, h) = root.getAttribute("viewBox").trim().split(Regex("[\\s,]+")).map(String::toFloat)
        val (cx, cy) = middle ?: (x + w / 2 to y + h / 2)
        val halfW = max(cx - x, x + w - cx)
        val halfH = max(cy - y, y + h - cy)
        grow = max(halfW, halfH) * 2 / max(w, h)
        root.setAttribute("viewBox", "${cx - halfW} ${cy - halfH} ${halfW * 2} ${halfH * 2}")
        root.setAttribute("width", "100%")
        root.setAttribute("height", "100%")

        val numbers = root.below().mapNotNull { it.sheet() }.filter { it > 0 }.distinct().sorted()
        whole = read(root)
        sheets = (listOf(0) + numbers).map { n -> read((root.cloneNode(true) as Element).apply { keepSheet(n) }) }
    }

    internal val sheetCount get() = sheets.size

    /** The whole logo on a square of [size] pixels. */
    internal fun picture(size: Int): Bitmap = draw(whole, size)

    /** Sheet [n] on a square of [size] pixels with its shadow around it, for which the bitmap is larger by [ROOM] on every side. */
    internal fun sheet(n: Int, size: Int): Bitmap {
        val flat = draw(sheets[n], size)
        val room = (size * ROOM).roundToInt()
        val out = Bitmap.createBitmap(size + room * 2, size + room * 2, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(out)
        val unit = size / 760f
        val shadows = if (n > 0) listOf(Shadow(10f + n * 9, 8f + n * 7, 0.32f), Shadow(4f, 3f, 0.36f)) else listOf(Shadow(16f, 6f, 0.2f), Shadow(2f, 2f, 0.24f))
        val at = IntArray(2)
        for (each in shadows) {
            val outline = flat.extractAlpha(Paint().apply { maskFilter = blur(each.blur * unit) }, at)
            canvas.drawBitmap(outline, room + at[0].toFloat(), room + at[1] + each.drop * unit, Paint().apply { color = SHADE.fade(each.alpha) })
        }
        canvas.drawBitmap(flat, room.toFloat(), room.toFloat(), null)
        return out
    }

    private class Shadow(val blur: Float, val drop: Float, val alpha: Float)

    internal companion object {
        /** The room around a paper sheet for its shadow, as a share of the sheet. */
        const val ROOM = 0.1f
        private val SHADE = Color.rgb(58, 42, 10)

        private fun draw(svg: SVG, size: Int): Bitmap =
            Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888).also { svg.renderToCanvas(Canvas(it), RectF(0f, 0f, size.toFloat(), size.toFloat())) }

        private fun read(root: Element): SVG {
            val text = StringWriter()
            TransformerFactory.newInstance().newTransformer().transform(DOMSource(root), StreamResult(text))
            return SVG.getFromString(text.toString())
        }

        private fun Element.children() = (0 until childNodes.length).mapNotNull { childNodes.item(it) as? Element }

        private fun Element.below(): List<Element> = children().flatMap { listOf(it) + it.below() }

        private fun Element.sheet() = getAttribute("data-sheet").toIntOrNull()

        /** Leaves sheet [n] in place, with the groups and the styles around it. */
        private fun Element.keepSheet(n: Int, around: Int = 0) {
            for (each in children()) {
                if (each.tagName == "defs" || each.tagName == "style") continue
                val on = each.sheet() ?: around
                if (on == n || each.below().any { it.sheet() == n }) each.keepSheet(n, on) else removeChild(each)
            }
        }
    }
}

/** A blur as wide as CSS's `shadowBlur` of [width] pixels, which counts twice the deviation. */
internal fun blur(width: Float) = BlurMaskFilter(((width / 2 - 0.5f) / 0.57735f).coerceAtLeast(0.1f), BlurMaskFilter.Blur.NORMAL)
