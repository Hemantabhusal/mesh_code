package np.edu.ioe.mesh.ui

import android.content.Context
import android.os.Bundle
import androidx.appcompat.app.AppCompatActivity
import np.edu.ioe.mesh.R

class MainActivity : AppCompatActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)

        if (savedInstanceState == null) {
            initializeMesh()
        }
    }

    private fun initializeMesh() {
        val profileDir = filesDir.absolutePath

        val prefs = getSharedPreferences("mesh", Context.MODE_PRIVATE)
        var nodeUrl = prefs.getString("node_url", DEFAULT_NODE_URL) ?: DEFAULT_NODE_URL
        val peerNode = prefs.getInt("peer_node", 0)
        var nodeUrlFinal = nodeUrl
        if (nodeUrlFinal != nodeUrl) {
            nodeUrl = nodeUrlFinal
        }

        // If peer node is configured, launch directly into the conversation list.
        // Otherwise show the setup fragment.
        if (peerNode in 1..65534) {
            try {
                mobile.Mobile.start(profileDir, nodeUrl, peerNode.toLong())
                openConversationList()
                return
            } catch (_: Exception) {
                // Start failed — fall through to setup.
            }
        }
        openSetup()
    }

    fun openSetup() {
        supportFragmentManager.beginTransaction()
            .replace(R.id.fragment_container, SetupFragment())
            .commit()
    }

    fun openConversationList() {
        supportFragmentManager.beginTransaction()
            .replace(R.id.fragment_container, ConversationListFragment())
            .commit()
    }

    fun openConversation(peerHash: String, peerName: String) {
        supportFragmentManager.beginTransaction()
            .replace(R.id.fragment_container, ConversationFragment.newInstance(peerHash, peerName))
            .addToBackStack(null)
            .commit()
    }

    override fun onDestroy() {
        super.onDestroy()
        if (!isChangingConfigurations) {
            try {
                mobile.Mobile.stop()
            } catch (_: Exception) {
            }
        }
    }

    companion object {
        const val DEFAULT_NODE_URL = "http://192.168.4.1"
    }
}
