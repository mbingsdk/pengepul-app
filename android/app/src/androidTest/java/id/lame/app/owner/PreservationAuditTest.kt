package id.lame.app.owner

import android.app.Application
import android.content.Context
import android.os.Bundle
import android.util.Base64
import android.util.Xml
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.runner.AndroidJUnitRunner
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.xmlpull.v1.XmlPullParser
import java.io.File
import java.security.KeyStore
import java.security.MessageDigest
import javax.crypto.Cipher
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** No LameApplication, Room, credential factory, activity or workers are initialized. */
open class PreservationAuditRunner:AndroidJUnitRunner(){
    override fun newApplication(cl:ClassLoader,className:String,context:Context):Application =
        super.newApplication(cl,Application::class.java.name,context)
}
class AuditOriginalRunner:PreservationAuditRunner()
class AuditA25Runner:PreservationAuditRunner()
class AuditA26Runner:PreservationAuditRunner()
class AuditA27Runner:PreservationAuditRunner()
class AuditA27bRunner:PreservationAuditRunner()
class AuditA3FieldRunner:PreservationAuditRunner()

class PreservationAuditTest {
    @Test fun auditReadOnlyFilesAndExistingKeys(){
        val args=InstrumentationRegistry.getArguments();assumeTrue(args.getString("a3.audit")=="true")
        val i=InstrumentationRegistry.getInstrumentation();val c=i.targetContext
        check(c.packageName==args.getString("a3.audit.package"))
        check(c.applicationContext.javaClass==Application::class.java){"Production application must never initialize during audit"}
        val root=File(c.applicationInfo.dataDir)
        fun hashes():JSONObject=JSONObject().also{json->
            val files=File(root,"databases").listFiles().orEmpty().filter{it.isFile}+
                File(root,"shared_prefs").listFiles().orEmpty().filter{it.isFile && "credentials" in it.name}
            files.sortedBy{it.path}.forEach{file->
                val hash=MessageDigest.getInstance("SHA-256").digest(file.readBytes()).joinToString(""){"%02x".format(it)}
                json.put(file.relativeTo(root).invariantSeparatorsPath,hash)
            }
        }
        val before=hashes();val store=KeyStore.getInstance("AndroidKeyStore").apply{load(null)}
        val keys=JSONArray()
        for(module in listOf("weighing","purchase","finance","inventory","sales")){
            val alias="lame_${module}_device";val exists=store.containsAlias(alias)
            val file=File(root,"shared_prefs/${module}_credentials.xml");val values=mutableMapOf<String,String>()
            if(file.exists())file.inputStream().use{stream->
                val parser=Xml.newPullParser().apply{setInput(stream,"UTF-8")}
                while(parser.eventType!=XmlPullParser.END_DOCUMENT){
                    if(parser.eventType==XmlPullParser.START_TAG && parser.name=="string"){
                        val name=parser.getAttributeValue(null,"name");values[name]=parser.nextText()
                    };parser.next()
                }
            }
            var count=0
            for((name,encoded) in values.filterKeys{it=="ciphertext" || it.endsWith(".ciphertext")}){
                check(exists);val iv=values.getValue(name.removeSuffix("ciphertext")+"iv")
                val key=store.getKey(alias,null) as SecretKey
                val cipher=Cipher.getInstance("AES/GCM/NoPadding").apply{init(Cipher.DECRYPT_MODE,key,GCMParameterSpec(128,Base64.decode(iv,Base64.NO_WRAP)))}
                val plain=cipher.doFinal(Base64.decode(encoded,Base64.NO_WRAP))
                try{check(plain.isNotEmpty());count++}finally{plain.fill(0)}
            }
            keys.put(JSONObject().put("module",module).put("present",exists).put("decryptable_entries",count))
        }
        check(before.toString()==hashes().toString()){"Read-only preservation audit changed protected files"}
        val result=JSONObject().put("package",c.packageName).put("plain_application",true).put("file_hashes",before).put("keystore",keys)
        i.sendStatus(0,Bundle().apply{putString("a3_audit",result.toString())})
    }
}
