package io.github.jagkubarev.vpntether

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.util.Log
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.CompositingStrategy
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.LocalLifecycleOwner
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.EncodeHintType
import com.google.zxing.LuminanceSource
import com.google.zxing.MultiFormatReader
import com.google.zxing.NotFoundException
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.GlobalHistogramBinarizer
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeWriter
import java.util.concurrent.Executors
import kotlin.math.max

object Qr {
    private val hints = mapOf(DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE), DecodeHintType.TRY_HARDER to true, DecodeHintType.CHARACTER_SET to "UTF-8")

    fun read(src: LuminanceSource): String? {
        for (s in listOf(src, src.invert())) for (b in listOf(HybridBinarizer(s), GlobalHistogramBinarizer(s))) {
            try { return MultiFormatReader().decode(BinaryBitmap(b), hints).text } catch (_: NotFoundException) { } catch (_: RuntimeException) { }
        }
        return null
    }

    fun fromImage(c: Context, u: Uri): String? = runCatching {
        val o = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        c.contentResolver.openInputStream(u).use { BitmapFactory.decodeStream(it, null, o) }
        o.inSampleSize = max(1, max(o.outWidth, o.outHeight) / 1600)
        o.inJustDecodeBounds = false
        val b = c.contentResolver.openInputStream(u).use { BitmapFactory.decodeStream(it, null, o) } ?: return null
        val px = IntArray(b.width * b.height)
        b.getPixels(px, 0, b.width, 0, 0, b.width, b.height)
        read(RGBLuminanceSource(b.width, b.height, px))
    }.onFailure { Log.w(TAG, "QR из картинки: $it") }.getOrNull()

    fun make(text: String): Bitmap? = runCatching {
        val m = QRCodeWriter().encode(text, BarcodeFormat.QR_CODE, 0, 0, mapOf(EncodeHintType.MARGIN to 0, EncodeHintType.CHARACTER_SET to "UTF-8"))
        val k = max(1, 720 / m.width)
        val n = m.width * k
        val px = IntArray(n * n) { if (m.get(it % n / k, it / n / k)) 0xFF000000.toInt() else 0xFFFFFFFF.toInt() }
        Bitmap.createBitmap(px, n, n, Bitmap.Config.ARGB_8888)
    }.getOrNull()

    fun fromCamera(p: ImageProxy): String? {
        val y = p.planes[0]
        val data = ByteArray(y.buffer.remaining()).also { y.buffer.get(it) }
        return read(PlanarYUVLuminanceSource(data, y.rowStride, p.height, 0, 0, p.width, p.height, false))
    }
}

/** Камера во весь экран: код читается сам, без кнопки. */
@Composable
fun ScanScreen(close: () -> Unit, onText: (String) -> Unit) {
    val ctx = LocalContext.current
    var granted by remember { mutableStateOf(ctx.checkSelfPermission(Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) }
    var denied by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf("") }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted = it; denied = !it }
    LaunchedEffect(Unit) { if (!granted) ask.launch(Manifest.permission.CAMERA) }
    BackHandler(onBack = close)
    Box(Modifier.fillMaxSize().background(Color.Black)) {
        if (granted) Camera({ error = it }, onText)
        if (granted && error.isEmpty()) Canvas(Modifier.fillMaxSize().graphicsLayer { compositingStrategy = CompositingStrategy.Offscreen }) {
            val s = size.minDimension * 0.68f
            val o = Offset((size.width - s) / 2, (size.height - s) / 2)
            drawRect(Color.Black.copy(alpha = 0.55f))
            drawRoundRect(Color.Transparent, o, Size(s, s), CornerRadius(28.dp.toPx()), blendMode = BlendMode.Clear)
        }
        Column(Modifier.fillMaxSize().safeDrawingPadding().padding(24.dp), Arrangement.SpaceBetween, Alignment.CenterHorizontally) {
            IconButton(close, Modifier.align(Alignment.End)) { Icon(Icons.Rounded.Close, "Закрыть", tint = Color.White) }
            if (denied) {
                Text("Без доступа к камере код не прочитать. Разрешите камеру в настройках приложения или выберите картинку с кодом.", color = Color.White, textAlign = TextAlign.Center)
                Button({ ctx.startActivity(android.content.Intent(android.provider.Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + ctx.packageName))) }) { Text("Открыть настройки") }
            } else Text(error.ifEmpty { "Наведите камеру на QR-код сервера или подписки" }, color = Color.White, style = ty.bodyLarge, textAlign = TextAlign.Center)
        }
    }
}

@Composable
private fun Camera(onError: (String) -> Unit, onText: (String) -> Unit) {
    val ctx = LocalContext.current
    val owner = LocalLifecycleOwner.current
    val view = remember { PreviewView(ctx) }
    AndroidView({ view }, Modifier.fillMaxSize())
    DisposableEffect(owner) {
        val worker = Executors.newSingleThreadExecutor()
        val main = ContextCompat.getMainExecutor(ctx)
        var provider: ProcessCameraProvider? = null
        var done = false
        val f = ProcessCameraProvider.getInstance(ctx)
        f.addListener({
            if (done) return@addListener
            try {
                val p = f.get()
                provider = p
                val preview = Preview.Builder().build().also { it.surfaceProvider = view.surfaceProvider }
                val scan = ImageAnalysis.Builder().setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST).build()
                scan.setAnalyzer(worker) { img ->
                    val t = img.use { Qr.fromCamera(it) }
                    if (t != null) main.execute { if (!done) { done = true; onText(t) } }
                }
                p.unbindAll()
                p.bindToLifecycle(owner, if (p.hasCamera(CameraSelector.DEFAULT_BACK_CAMERA)) CameraSelector.DEFAULT_BACK_CAMERA else CameraSelector.DEFAULT_FRONT_CAMERA, preview, scan)
            } catch (e: Exception) {
                Log.e(TAG, "камера: $e")
                onError("Камера не открылась. Выберите картинку с кодом в окне «Добавить».")
            }
        }, main)
        onDispose { done = true; provider?.unbindAll(); worker.shutdown() }
    }
}
