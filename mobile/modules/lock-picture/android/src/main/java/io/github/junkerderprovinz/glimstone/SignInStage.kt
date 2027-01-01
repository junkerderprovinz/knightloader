package io.github.junkerderprovinz.glimstone

import android.graphics.Canvas
import android.graphics.Color
import kotlin.math.floor
import kotlin.math.min
import kotlin.math.roundToInt
import kotlin.math.sin

// The stage the pictures of the sign-in screens are painted on, as stage.ts and
// signInScene.ts in the core. Lengths are in dp and times in seconds.

/** A key or a refusal that has not come yet counts as this long ago. */
internal const val LONG_AGO = 99f

/** The clock of a picture that does not move, late enough for everything to have arrived. */
internal const val ARRIVED = 40f

/** From this width on the form stands beside the logo, below it under it. */
private const val WIDE = 700f

internal class SignInFrame {
    var w = 0f
    var h = 0f

    /** The middle of the logo's place and its radius. */
    var x = 0f
    var y = 0f
    var r = 80f

    /** Whether the form stands under the logo instead of beside it. */
    var phone = true

    /** How far the picture may come towards the form, along x or, on a phone, along y. */
    var wall = 0f

    var dark = true
    var ground = Color.BLACK

    /** Since the picture came up. */
    var s = 0f
    var dt = 0f

    var touched = false
    var touchX = 0f
    var touchY = 0f

    /** How far things go from the finger, `signinReach` of the motion level. */
    var reach = 1f
    val still get() = reach == 0f

    var struck = LONG_AGO
    var bad = LONG_AGO

    /** Since the way into the app opened, 0 before. */
    var away = 0f
}

internal interface SignInPainter {
    /** Called whenever the logo's place changes. */
    fun lay(f: SignInFrame) = Unit

    fun paint(canvas: Canvas, f: SignInFrame)
}

internal class SignInPlace(val w: Float, val h: Float, val phone: Boolean, val x: Float, val y: Float, val r: Float, val wall: Float)

/** Whether a page of width [w] has the form beside the logo. */
internal fun signInWide(w: Float) = w >= WIDE

/**
 * Where the picture stands on a page of [w] by [h]. [left] and [top] are the
 * corner of the app's name and what follows it, which the picture stays clear of.
 * The particles draw the logo larger than its place by [grow].
 */
internal fun signInPlace(scene: GlimSignInScene, w: Float, h: Float, left: Float, top: Float, grow: Float = 1f): SignInPlace {
    val (high, wide, narrow) = when (scene) {
        GlimSignInScene.Paper -> Triple(0.58f, 0.34f, 0.67f)
        GlimSignInScene.Glass -> Triple(0.66f, 0.4f, 0.74f)
        else -> Triple(0.74f, 0.44f, 0.84f)
    }
    if (signInWide(w)) return SignInPlace(w, h, false, w * 0.28f, h / 2, min(h * high, w * wide) / 2, min(w * 0.665f, left - w * 0.012f))
    val y = min(h * 0.27f, top / 2)
    val room = y * 0.9f / if (scene == GlimSignInScene.Grains) grow else 1f
    return SignInPlace(w, h, true, w / 2, y, min(w * narrow / 2, room), min(h * 0.625f, top - h * 0.05f))
}

internal fun signInPainter(scene: GlimSignInScene, mark: GlimSignInMark): SignInPainter = when (scene) {
    GlimSignInScene.Paper -> PaperPainter(mark.colours)
    GlimSignInScene.Glass -> GlassPainter(mark.colours)
    else -> GrainsPainter(mark)
}

internal fun unit(v: Float) = v.coerceIn(0f, 1f)

internal fun easeOut(v: Float): Float {
    val left = 1 - unit(v)
    return 1 - left * left * left
}

internal fun smooth(from: Float, to: Float, v: Float): Float {
    val t = unit((v - from) / (to - from))
    return t * t * (3 - 2 * t)
}

/** The same number between 0 and 1 for the same [seed], so a picture looks alike on every visit. */
internal fun rand(seed: Int): Float {
    val v = sin(seed * 127.1 + 311.7) * 43758.5453
    return (v - floor(v)).toFloat()
}

internal fun mix(a: Int, b: Int, t: Float): Int {
    fun part(from: Int, to: Int) = (from + (to - from) * t).roundToInt()
    return Color.rgb(part(Color.red(a), Color.red(b)), part(Color.green(a), Color.green(b)), part(Color.blue(a), Color.blue(b)))
}

/** What the particles and the plain card's logo turn on a refusal. */
internal val REFUSED = Color.rgb(226, 44, 46)

internal fun Int.fade(alpha: Float): Int = (this and 0xFFFFFF) or ((unit(alpha) * 255).roundToInt() shl 24)
