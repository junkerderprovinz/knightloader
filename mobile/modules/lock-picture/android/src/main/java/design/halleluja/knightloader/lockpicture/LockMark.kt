package design.halleluja.knightloader.lockpicture

import android.content.Context
import io.github.junkerderprovinz.glimstone.GlimSignInMark

// The web's SIGN_IN_MARK in web/src/lib/signInPicture.ts, whose logo is copied
// to res/raw. check-lock-picture.mjs compares both.
private val COLOURS = listOf("#382112", "#5d381d", "#7c4d33", "#ba8331", "#e6bc59")
private val MIDDLE = 349.6f to 523f

private var read: GlimSignInMark? = null

/** The app's logo for the pictures, read once since a new one would start a picture over. */
@Synchronized
internal fun lockMark(context: Context): GlimSignInMark =
  read ?: GlimSignInMark(sheets(context), COLOURS, MIDDLE).also { read = it }

// The shield is the first group and the lower sheet of the paper cut, and the
// sword's groups together are the upper one.
private fun sheets(context: Context): String {
  val logo = context.resources.openRawResource(R.raw.logo).bufferedReader().use { it.readText() }
  var part = 0
  return logo.replace(Regex("^ {6}<g>", RegexOption.MULTILINE)) { "<g data-sheet=\"${if (part++ == 0) 1 else 2}\">" }
}
