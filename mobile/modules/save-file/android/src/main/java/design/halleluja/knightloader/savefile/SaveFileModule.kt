package design.halleluja.knightloader.savefile

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.DocumentsContract
import android.provider.OpenableColumns
import expo.modules.kotlin.activityresult.AppContextActivityResultContract
import expo.modules.kotlin.activityresult.AppContextActivityResultLauncher
import expo.modules.kotlin.functions.Coroutine
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import java.io.Serializable

/**
 * Android's own "save as" window, which may save into Download itself where
 * the folder picker refuses it, and the write into the file picked there.
 */
class SaveFileModule : Module() {
  private lateinit var saveAs: AppContextActivityResultLauncher<Target, String?>

  override fun definition() = ModuleDefinition {
    Name("KnightSaveFile")

    RegisterActivityContracts {
      saveAs = registerForActivityResult(SaveAs())
    }

    AsyncFunction("pickTargetAsync") Coroutine { name: String, mime: String, initialUri: String? ->
      saveAs.launch(Target(name, mime, initialUri))
    }

    AsyncFunction("writeAsync") { uri: String, text: String ->
      write(uri, text.toByteArray(Charsets.UTF_8))
    }

    AsyncFunction("writeBytesAsync") { uri: String, bytes: ByteArray ->
      write(uri, bytes)
    }
  }

  private fun write(uri: String, bytes: ByteArray): String {
    val context = appContext.reactContext ?: throw IllegalStateException("no context to write with")
    val target = Uri.parse(uri)
    val out = context.contentResolver.openOutputStream(target, "wt")
      ?: throw IllegalStateException("$uri does not open for writing")
    out.use { it.write(bytes) }
    return shownPath(context, target)
  }
}

private data class Target(val name: String, val mime: String, val initialUri: String?) : Serializable

private class SaveAs : AppContextActivityResultContract<Target, String?> {
  override fun createIntent(context: Context, input: Target): Intent =
    Intent(Intent.ACTION_CREATE_DOCUMENT).apply {
      addCategory(Intent.CATEGORY_OPENABLE)
      type = input.mime
      putExtra(Intent.EXTRA_TITLE, input.name)
      input.initialUri?.let { putExtra(DocumentsContract.EXTRA_INITIAL_URI, Uri.parse(it)) }
    }

  override fun parseResult(input: Target, resultCode: Int, intent: Intent?): String? =
    if (resultCode == Activity.RESULT_OK) intent?.data?.toString() else null
}

/** The path as the phone's own files app shows it, such as Download/name.json. */
private fun shownPath(context: Context, uri: Uri): String {
  if (uri.authority == "com.android.externalstorage.documents") {
    return DocumentsContract.getDocumentId(uri).substringAfter(':')
  }
  context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use {
    if (it.moveToFirst()) return it.getString(0)
  }
  return uri.lastPathSegment ?: uri.toString()
}
